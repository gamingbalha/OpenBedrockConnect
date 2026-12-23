package core

import (
	"context"
	"strconv"

	"github.com/df-mc/go-nethernet"
	"sync/atomic"
	"testing"
	"time"
)

func startTestStandIn(t *testing.T, fav Favourite) (*lanMux, *standIn, *atomic.Int32) {
	t.Helper()
	useLoopbackWebRTC(t)
	m := newTestLAN(t)
	w := addTestWorld(t, m, uint64(fav.GUID), fav.Name)
	var n atomic.Int32
	s, err := startStandIn(fav, w, testKey(t), webrtcAPI, quietLog, standInEvents{Transferred: func() { n.Add(1) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.close() })
	return m, s, &n
}

func TestStandInTransfers(t *testing.T) {
	fav := Favourite{ID: testFavID, Name: "Test", Host: "play.example.com", Port: 19133, GUID: 101}
	m, _, n := startTestStandIn(t, fav)
	c := newConsole(t, "127.0.0.1:0", m.addr())
	waitForWorlds(t, c, 101)
	tr := readTransfer(t, joinWorld(t, c, loopbackAPI(), 101))
	if tr.Address != "play.example.com" || tr.Port != 19133 {
		t.Fatalf("transfer to %s:%d", tr.Address, tr.Port)
	}
	if !waitFor(t, time.Second, func() bool { return n.Load() == 1 }) {
		t.Fatalf("Transferred called %d times", n.Load())
	}
}

func TestStandInCloseDuringJoin(t *testing.T) {
	old := transferGrace
	transferGrace = time.Minute
	t.Cleanup(func() { transferGrace = old })
	fav := Favourite{ID: testFavID, Name: "Test", Host: "10.0.0.9", Port: 19200, GUID: 101}
	m, s, _ := startTestStandIn(t, fav)
	c := newConsole(t, "127.0.0.1:0", m.addr())
	waitForWorlds(t, c, 101)
	readTransfer(t, joinWorld(t, c, loopbackAPI(), 101))
	done := make(chan struct{})
	go func() { s.close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("close did not return within 2s while a console was connected")
	}
}

// stallJoin opens a NetherNet connection to the world but never logs in.
// It returns a channel that is closed when the server hangs up.
func stallJoin(t *testing.T, m *lanMux, worldID uint64) <-chan struct{} {
	t.Helper()
	c := newConsole(t, "127.0.0.1:0", m.addr())
	waitForWorlds(t, c, worldID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := nethernet.Dialer{API: loopbackAPI(), Log: quietLog}.DialContext(ctx, strconv.FormatUint(worldID, 10), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	hungUp := make(chan struct{})
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := conn.Read(buf); err != nil {
				close(hungUp)
				return
			}
		}
	}()
	return hungUp
}

func TestStandInDropsStalledLogin(t *testing.T) {
	old := joinTimeout
	joinTimeout = time.Second
	t.Cleanup(func() { joinTimeout = old })
	fav := Favourite{ID: testFavID, Name: "Test", Host: "10.0.0.9", Port: 19200, GUID: 101}
	m, _, _ := startTestStandIn(t, fav)
	select {
	case <-stallJoin(t, m, 101):
	case <-time.After(5 * time.Second):
		t.Fatal("a console that never logged in was not dropped after joinTimeout")
	}
}

func TestStandInCloseDropsStalledLogin(t *testing.T) {
	fav := Favourite{ID: testFavID, Name: "Test", Host: "10.0.0.9", Port: 19200, GUID: 101}
	m, s, _ := startTestStandIn(t, fav)
	hungUp := stallJoin(t, m, 101)
	time.Sleep(200 * time.Millisecond)
	done := make(chan struct{})
	go func() { s.close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("close did not return within 2s")
	}
	select {
	case <-hungUp:
	case <-time.After(3 * time.Second):
		t.Fatal("close left a console that was still logging in connected")
	}
}
