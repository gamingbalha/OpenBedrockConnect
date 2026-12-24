package mobile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

// fakeEngine pretends to run LAN worlds.
type fakeEngine struct {
	mu        sync.Mutex
	infos     map[string]core.EmulatorInfo
	failStart map[string]error
	starts    int
}

func (e *fakeEngine) Start(f core.Favourite) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.starts++
	if err := e.failStart[f.ID]; err != nil {
		return err
	}
	e.infos[f.ID] = core.EmulatorInfo{FavouriteID: f.ID, Name: f.Name}
	return nil
}

func (e *fakeEngine) Stop(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.infos, id)
	return nil
}

func (e *fakeEngine) StopAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.infos)
}

func (e *fakeEngine) List() []core.EmulatorInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []core.EmulatorInfo
	for _, i := range e.infos {
		out = append(out, i)
	}
	return out
}

func (e *fakeEngine) transfer(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	i := e.infos[id]
	i.Transfers++
	e.infos[id] = i
}

// testApp is an App with a fake engine, clock and list of interfaces. Its own
// watch is too slow to run during a test, so tests call check themselves.
type testApp struct {
	*App
	t   *testing.T
	dir string
	eng *fakeEngine

	mu    sync.Mutex
	clock time.Time
	ifs   []iface
}

func wifi(cidr string) []iface {
	return []iface{{net.FlagUp | net.FlagBroadcast, addrs(cidr)}}
}

func addrs(cidrs ...string) (out []net.Addr) {
	for _, c := range cidrs {
		ip, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, &net.IPNet{IP: ip, Mask: n.Mask})
	}
	return out
}

func newTestApp(t *testing.T, dir string) *testApp {
	t.Helper()
	ta := &testApp{t: t, dir: dir, eng: &fakeEngine{infos: map[string]core.EmulatorInfo{}, failStart: map[string]error{}},
		clock: time.Unix(1_800_000_000, 0), ifs: wifi("192.168.178.20/24")}
	upPath := filepath.Join(dir, "update.json")
	if _, err := os.Stat(upPath); err != nil { // checked just now, so no test asks GitHub
		ta.must(os.WriteFile(upPath, fmt.Appendf(nil, `{"checked":%d,"newest":"v1.0.4"}`, time.Now().Unix()), 0o600))
	}
	a, err := open(dir, "1.0.3", system{
		engine: func(func(net.IP) bool, string) core.Engine { return ta.eng },
		ifaces: func() ([]iface, error) { ta.mu.Lock(); defer ta.mu.Unlock(); return ta.ifs, nil },
		now:    func() time.Time { ta.mu.Lock(); defer ta.mu.Unlock(); return ta.clock },
	})
	if err != nil {
		t.Fatal(err)
	}
	ta.App = a
	return ta
}

func (ta *testApp) setIfaces(ifs []iface) { ta.mu.Lock(); ta.ifs = ifs; ta.mu.Unlock() }

// pass moves the clock on in the steps of the watch and checks after each, as on the phone.
func (ta *testApp) pass(d time.Duration) {
	for d > 0 {
		step := min(d, 5*time.Second)
		ta.mu.Lock()
		ta.clock = ta.clock.Add(step)
		ta.mu.Unlock()
		ta.check()
		d -= step
	}
}

func (ta *testApp) add(name string) string {
	ta.t.Helper()
	if err := ta.Create(name, "example.invalid", 19132); err != nil {
		ta.t.Fatal(err)
	}
	favs := ta.view().Favourites
	return favs[len(favs)-1].ID
}

func (ta *testApp) must(err error) {
	ta.t.Helper()
	if err != nil {
		ta.t.Fatal(err)
	}
}

func (ta *testApp) view() stateView {
	ta.t.Helper()
	var v stateView
	if err := json.Unmarshal([]byte(ta.State()), &v); err != nil {
		ta.t.Fatal(err)
	}
	return v
}

func (ta *testApp) stopsAt(id string) int64 {
	for _, f := range ta.view().Favourites {
		if f.ID == id {
			return f.StopsAt
		}
	}
	ta.t.Fatalf("no favourite %s", id)
	return 0
}

func (ta *testApp) wantRunning(when string, ids ...string) {
	ta.t.Helper()
	var got []string
	for _, f := range ta.view().Favourites {
		if f.Running {
			got = append(got, f.ID)
		}
	}
	slices.Sort(got)
	slices.Sort(ids)
	if !slices.Equal(got, ids) {
		ta.t.Errorf("%s: %d worlds run, want %d", when, len(got), len(ids))
	}
}

func (ta *testApp) wantNote(want string) {
	ta.t.Helper()
	if n := ta.view().Note; n != want {
		ta.t.Errorf("note = %q, want %q", n, want)
	}
}

func TestOpenForgetsRunning(t *testing.T) {
	dir := t.TempDir()
	f, err := core.NewFavourite("Creative", "example.invalid", 19132)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.SaveState(filepath.Join(dir, "state.json"), core.State{Favourites: []core.Favourite{f}, Running: []string{f.ID}}); err != nil {
		t.Fatal(err)
	}
	ta := newTestApp(t, dir)
	if n := ta.Running(); n != 0 || ta.eng.starts != 0 {
		t.Errorf("Running = %d after %d starts", n, ta.eng.starts)
	}
	if v := ta.view().Favourites; len(v) != 1 || v[0].ID != f.ID || v[0].Running {
		t.Errorf("favourites = %+v", v)
	}
}

func TestUpdateNoticeAndItsSwitch(t *testing.T) {
	dir := t.TempDir()
	ta := newTestApp(t, dir)
	if got, want := ta.view().Update, (core.UpdateView{Version: "1.0.3", Newer: "1.0.4", Ask: true}); got != want {
		t.Errorf("on: %+v, want %+v", got, want)
	}
	ta.must(ta.SetAsk(false))
	for when, app := range map[string]*testApp{"off": ta, "off after a restart": newTestApp(t, dir)} {
		if got, want := app.view().Update, (core.UpdateView{Version: "1.0.3"}); got != want {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
}

func TestOpenRefusesDamagedState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, ""); err == nil {
		t.Fatal("a damaged list was accepted")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "garbage" {
		t.Fatalf("file = %q, %v", b, err)
	}
}

// The Kotlin test UiStateTest reads the same file.
func TestStateMatchesSample(t *testing.T) {
	dir := t.TempDir()
	fav := func(id, name, host string, guid int64) core.Favourite {
		return core.Favourite{ID: id, Name: name, Host: host, Port: 19132, GUID: guid}
	}
	online, problem := fav("a1", "Creative", "play.example.com", 101), fav("b2", "Survival", "survival.example.com", 102)
	failed, off := fav("c3", "Broken", "broken.example.com", 103), fav("d4", "Lobby", "lobby.example.com", 104)
	if err := core.SaveState(filepath.Join(dir, "state.json"), core.State{Favourites: []core.Favourite{online, problem, failed, off}}); err != nil {
		t.Fatal(err)
	}
	ta := newTestApp(t, dir)
	ta.eng.failStart[failed.ID] = errors.New("UDP port 7551 is already in use on this device (is Minecraft running here?)")
	ta.must(ta.Start(online.ID))
	ta.must(ta.Start(problem.ID))
	if ta.Start(failed.ID) == nil {
		t.Fatal("the failed start was not reported")
	}
	ta.eng.infos[online.ID] = core.EmulatorInfo{FavouriteID: online.ID, Name: online.Name, Target: "play.example.com:19132",
		Online: true, Players: 3, MaxPlayers: 20, ServerVersion: "1.26.71", Transfers: 2, ConsoleChecked: true}
	ta.eng.infos[problem.ID] = core.EmulatorInfo{FavouriteID: problem.ID, Name: problem.Name, Target: "survival.example.com:19132",
		LastError: "no answer", Hint: "A hint.", ConsoleChecked: true, ConsoleProblem: "It has no HTTPS."}

	var got bytes.Buffer
	if err := json.Indent(&got, []byte(ta.State()), "", "  "); err != nil {
		t.Fatal(err)
	}
	got.WriteByte('\n')
	const sample = "testdata/state.json"
	if os.Getenv("OBC_UPDATE_SAMPLE") != "" {
		ta.must(os.WriteFile(sample, got.Bytes(), 0o644))
	}
	want, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("State() differs from %s:\n%s", sample, got.String())
	}
}
