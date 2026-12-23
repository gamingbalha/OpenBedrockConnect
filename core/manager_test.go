package core

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet/discovery"
)

func newTestManager(t *testing.T, listen string) *Manager {
	t.Helper()
	useLoopbackWebRTC(t)
	oldS, oldQ := statusInterval, queryTimeout
	statusInterval, queryTimeout = 100*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { statusInterval, queryTimeout = oldS, oldQ })
	m := NewManager(Options{ListenAddr: listen, KeyDir: t.TempDir(), Logger: quietLog})
	t.Cleanup(m.StopAll)
	return m
}

func mustFav(t *testing.T, name, host string, port int) Favourite {
	t.Helper()
	f, err := NewFavourite(name, host, port)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func infoFor(m *Manager, id string) (EmulatorInfo, bool) {
	for _, i := range m.List() {
		if i.FavouriteID == id {
			return i, true
		}
	}
	return EmulatorInfo{}, false
}

func TestManagerTwoWorldsDiscoverAndTransfer(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	a := mustFav(t, "A", "a.example.com", 19132)
	b := mustFav(t, "B", "10.0.0.9", 19200)
	for _, f := range []Favourite{a, b} {
		if err := m.Start(f); err != nil {
			t.Fatal(err)
		}
	}
	c := newConsole(t, "127.0.0.1:0", m.lanAddr())
	names := waitForWorlds(t, c, uint64(a.GUID), uint64(b.GUID))
	if names[uint64(a.GUID)] != "A" || names[uint64(b.GUID)] != "B" {
		t.Fatalf("names %v", names)
	}
	tr := readTransfer(t, joinWorld(t, c, loopbackAPI(), uint64(b.GUID)))
	if tr.Address != "10.0.0.9" || tr.Port != 19200 {
		t.Fatalf("transfer to %s:%d", tr.Address, tr.Port)
	}
	if !waitFor(t, 2*time.Second, func() bool { i, _ := infoFor(m, b.ID); return i.Transfers == 1 }) {
		i, _ := infoFor(m, b.ID)
		t.Fatalf("B transfers %d", i.Transfers)
	}
	if i, _ := infoFor(m, a.ID); i.Transfers != 0 || i.Target != "a.example.com:19132" {
		t.Fatalf("A info %+v", i)
	}
}

func TestManagerWorldShowsWhileServerOffline(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "Gone", "no-such-host.invalid", 19132)
	if err := m.Start(f); err != nil {
		t.Fatal(err)
	}
	c := newLANClient(t, m.lan)
	c.send(&discovery.RequestPacket{})
	if got := c.responses(1, time.Second); got[uint64(f.GUID)] != "Gone" {
		t.Fatalf("responses %v", got)
	}
	if !waitFor(t, 3*time.Second, func() bool { i, _ := infoFor(m, f.ID); return i.LastError != "" }) {
		t.Fatal("no LastError after polling an unresolvable host")
	}
	if i, _ := infoFor(m, f.ID); i.Online {
		t.Fatal("reported online")
	}
}

func TestManagerPortInUse(t *testing.T) {
	busy, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := busy.LocalAddr().String()
	m := newTestManager(t, addr)
	f := mustFav(t, "A", "a.example.com", 19132)
	err = m.Start(f)
	if err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("Start on a busy port: %v", err)
	}
	if len(m.List()) != 0 {
		t.Fatal("half-started emulator listed")
	}
	busy.Close()
	if err := m.Start(f); err != nil {
		t.Fatalf("Start after the port was freed: %v", err)
	}
}

func TestManagerStartStopRules(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	a := mustFav(t, "A", "a.example.com", 19132)
	b := mustFav(t, "B", "b.example.com", 19132)
	if err := m.Start(a); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(a); err == nil {
		t.Fatal("started the same favourite twice")
	}
	if err := m.Stop("unknown"); err == nil {
		t.Fatal("stopped an unknown favourite")
	}
	addr := m.lanAddr().String()
	if err := m.Stop(a.ID); err != nil {
		t.Fatal(err)
	}
	free, err := net.ListenPacket("udp", addr)
	if err != nil {
		t.Fatalf("LAN port still held after the last emulator stopped: %v", err)
	}
	free.Close()

	for _, f := range []Favourite{a, b} {
		if err := m.Start(f); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() { m.StopAll(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("StopAll took longer than 3s")
	}
	if len(m.List()) != 0 {
		t.Fatal("emulators listed after StopAll")
	}
}

func TestManagerKeyIsReused(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "A", "a.example.com", 19132)
	for i := 0; i < 2; i++ {
		if err := m.Start(f); err != nil {
			t.Fatal(err)
		}
		if err := m.Stop(f.ID); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(m.opts.KeyDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != f.ID+".key" {
		t.Fatalf("key dir has %v", entries)
	}
}

func TestManagerHintClearedAfterTransfer(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "A", "10.0.0.9", 19200)
	if err := m.Start(f); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	e := m.running[f.ID]
	m.mu.Unlock()
	e.noteHint(HintNotSignedIn)
	c := newConsole(t, "127.0.0.1:0", m.lanAddr())
	waitForWorlds(t, c, uint64(f.GUID))
	readTransfer(t, joinWorld(t, c, loopbackAPI(), uint64(f.GUID)))
	if !waitFor(t, 2*time.Second, func() bool { i, _ := infoFor(m, f.ID); return i.Transfers == 1 }) {
		t.Fatal("no transfer counted")
	}
	if i, _ := infoFor(m, f.ID); i.Hint != "" {
		t.Fatalf("hint still shown after a successful transfer: %q", i.Hint)
	}
}
