package core

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// libEngine records what the library asks the engine to do.
type libEngine struct {
	mu        sync.Mutex
	running   []Favourite
	calls     []string
	failStart map[string]error
}

func (e *libEngine) Start(f Favourite) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start "+f.ID)
	if err := e.failStart[f.ID]; err != nil {
		return err
	}
	e.running = append(e.running, f)
	return nil
}

func (e *libEngine) Stop(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stop "+id)
	e.running = slices.DeleteFunc(e.running, func(f Favourite) bool { return f.ID == id })
	return nil
}

func (e *libEngine) StopAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stopall")
	e.running = nil
}

func (e *libEngine) List() []EmulatorInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []EmulatorInfo
	for _, f := range e.running {
		out = append(out, EmulatorInfo{FavouriteID: f.ID, Name: f.Name})
	}
	return out
}

func newTestLibrary(t *testing.T) (*Library, *libEngine, LibraryConfig) {
	t.Helper()
	dir := t.TempDir()
	eng := &libEngine{failStart: map[string]error{}}
	cfg := LibraryConfig{Engine: eng, StatePath: filepath.Join(dir, "state.json"), KeyDir: filepath.Join(dir, "keys")}
	return NewLibrary(cfg), eng, cfg
}

func mustCreate(t *testing.T, l *Library, name string) Favourite {
	t.Helper()
	f, err := l.Create(name, "example.invalid", 19132)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLibraryLifecycle(t *testing.T) {
	l, eng, cfg := newTestLibrary(t)
	if v := l.View(); v == nil || len(v) != 0 {
		t.Fatalf("empty View = %#v, want an empty list", v)
	}
	f := mustCreate(t, l, "Creative")
	if err := l.Start(f.ID); err != nil {
		t.Fatal(err)
	}
	if st, err := LoadState(cfg.StatePath); err != nil || !slices.Equal(st.Running, []string{f.ID}) {
		t.Fatalf("saved state = %+v, %v", st, err)
	}
	if v := l.View(); !v[0].Running || v[0].Info == nil {
		t.Fatalf("View = %+v", v)
	}
	g, err := l.Edit(f.ID, " Survival ", "example.org", 19133)
	if err != nil {
		t.Fatal(err)
	}
	if g.ID != f.ID || g.GUID != f.GUID || g.Name != "Survival" || g.Host != "example.org" || g.Port != 19133 {
		t.Fatalf("edited = %+v", g)
	}
	if want := []string{"start " + f.ID, "stop " + f.ID, "start " + f.ID}; !slices.Equal(eng.calls, want) {
		t.Fatalf("calls = %v, want %v", eng.calls, want)
	}
	if eng.running[0].Host != "example.org" {
		t.Fatalf("running = %+v", eng.running)
	}
	if err := os.MkdirAll(cfg.KeyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(KeyPath(cfg.KeyDir, f.ID), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(f.ID); err != nil {
		t.Fatal(err)
	}
	if len(eng.running) != 0 {
		t.Fatal("still running after Remove")
	}
	if _, err := os.Stat(KeyPath(cfg.KeyDir, f.ID)); !os.IsNotExist(err) {
		t.Fatalf("key file: %v", err)
	}
	if st, err := LoadState(cfg.StatePath); err != nil || len(st.Favourites)+len(st.Running) != 0 {
		t.Fatalf("saved state = %+v, %v", st, err)
	}
}

func TestLibraryErrors(t *testing.T) {
	l, _, cfg := newTestLibrary(t)
	f := mustCreate(t, l, "Creative")
	before, view := mustRead(t, cfg.StatePath), l.View()

	_, editErr := l.Edit("nope", "a", "example.org", 1)
	for what, err := range map[string]error{"Edit": editErr, "Remove": l.Remove("nope"), "Start": l.Start("nope"), "Stop": l.Stop("nope")} {
		if !errors.Is(err, ErrNoSuchServer) {
			t.Errorf("%s of an unknown ID: %v", what, err)
		}
	}
	_, createErr := l.Create("", "example.org", 19132)
	_, portErr := l.Edit(f.ID, "Creative", "example.org", 0)
	_, importErr := l.Import([]byte("garbage"))
	for what, err := range map[string]error{"empty name": createErr, "port 0": portErr, "broken file": importErr} {
		var in *InputError
		if !errors.As(err, &in) {
			t.Errorf("%s: %v is not an InputError", what, err)
		}
	}
	if portErr.Error() != "port 0 is not between 1 and 65535" {
		t.Errorf("text = %q", portErr)
	}
	if !reflect.DeepEqual(l.View(), view) || mustRead(t, cfg.StatePath) != before {
		t.Error("an error changed the list")
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLibraryStartAllReportsEach(t *testing.T) {
	l, eng, _ := newTestLibrary(t)
	mustCreate(t, l, "One")
	two := mustCreate(t, l, "Two")
	mustCreate(t, l, "Three")
	eng.failStart[two.ID] = errors.New("boom")
	if err := l.StartAll(); err == nil || err.Error() != "Two: boom" {
		t.Fatalf("StartAll = %v", err)
	}
	for _, v := range l.View() {
		if failed := v.ID == two.ID; v.Running == failed || (v.StartError == "boom") != failed {
			t.Errorf("%s: running %v, start error %q", v.Name, v.Running, v.StartError)
		}
	}
	delete(eng.failStart, two.ID)
	if err := l.Start(two.ID); err != nil {
		t.Fatal(err)
	}
	for _, v := range l.View() {
		if !v.Running || v.StartError != "" {
			t.Errorf("%s: running %v, start error %q", v.Name, v.Running, v.StartError)
		}
	}
}

func TestLibrarySecondStartIsHarmless(t *testing.T) {
	l, eng, _ := newTestLibrary(t)
	f := mustCreate(t, l, "Creative")
	for range 2 {
		if err := l.Start(f.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(strings.Join(eng.calls, ","), "start"); n != 1 {
		t.Fatalf("engine started %d times", n)
	}
}
