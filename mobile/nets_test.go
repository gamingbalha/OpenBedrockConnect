package mobile

import (
	"net"
	"testing"
	"time"
)

func TestPhoneNetsSkipsMobileAndVPN(t *testing.T) {
	nets := phoneNets([]iface{
		{net.FlagUp | net.FlagBroadcast, addrs("192.168.178.20/24", "fe80::1/64")},    // wlan0
		{net.FlagUp, addrs("10.20.30.40/30")},                                         // rmnet_data0
		{net.FlagUp | net.FlagPointToPoint | net.FlagBroadcast, addrs("10.8.0.2/24")}, // tun0
		{net.FlagUp | net.FlagLoopback | net.FlagBroadcast, addrs("127.0.0.1/8")},     // lo
		{net.FlagBroadcast, addrs("192.168.5.1/24")},                                  // wlan1, down
		{net.FlagUp | net.FlagBroadcast, addrs("203.0.113.5/24")},                     // eth0, public
	})
	if len(nets) != 1 || nets[0].String() != "192.168.178.0/24" {
		t.Fatalf("nets = %v, want only 192.168.178.0/24", nets)
	}
}

func TestStartNeedsNetwork(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	id := ta.add("Creative")
	ta.setIfaces(nil)
	for what, err := range map[string]error{"Start": ta.Start(id), "StartAll": ta.StartAll()} {
		if err == nil || err.Error() != noteNoNetwork {
			t.Errorf("%s = %v", what, err)
		}
	}
	if ta.eng.starts != 0 {
		t.Errorf("the engine was started %d times", ta.eng.starts)
	}
	ta.wantNote(noteNoNetwork)
	ta.setIfaces(wifi("192.168.178.20/24"))
	ta.must(ta.Start(id))
	ta.wantNote("")
}

func TestLANRuleFollowsStart(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	id := ta.add("Creative")
	if ta.isLAN(net.ParseIP("192.168.178.7")) {
		t.Error("allowed before the first start")
	}
	ta.must(ta.Start(id))
	for ip, want := range map[string]bool{"192.168.178.7": true, "10.20.30.40": false, "8.8.8.8": false, "::1": false} {
		if ta.isLAN(net.ParseIP(ip)) != want {
			t.Errorf("%s allowed = %v", ip, !want)
		}
	}
}

func TestWorldsStopWhenNetworkIsGone(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	id := ta.add("Creative")
	home := wifi("192.168.178.20/24")
	ta.must(ta.Start(id))
	ta.pass(10 * time.Minute)

	ta.setIfaces(nil)
	ta.pass(55 * time.Second)
	ta.setIfaces(home)
	ta.pass(5 * time.Minute)
	ta.wantRunning("after a short gap", id)
	ta.wantNote("")

	for what, ifs := range map[string][]iface{"gone": nil, "another network": wifi("10.0.0.5/24")} {
		ta.setIfaces(home)
		ta.must(ta.Start(id))
		ta.setIfaces(ifs)
		ta.pass(55 * time.Second)
		ta.wantRunning(what+", 55 s", id)
		ta.pass(5 * time.Second)
		if ta.Running() != 0 {
			t.Errorf("%s: still running after a minute", what)
		}
		ta.wantNote(noteLeft)
	}
}

// The other tests call check themselves; this one shows that a start really begins the watch.
func TestWatchRunsWhileWorldsRun(t *testing.T) {
	old := checkInterval
	checkInterval = 5 * time.Millisecond
	ta := newTestApp(t, t.TempDir())
	checkInterval = old
	id := ta.add("Creative")
	for range 2 { // the watch ends with the last world and begins again
		ta.must(ta.Start(id))
		ta.mu.Lock()
		ta.clock = ta.clock.Add(3 * time.Hour)
		ta.mu.Unlock()
		for end := time.Now().Add(5 * time.Second); ta.Running() != 0; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the world was not stopped")
			}
		}
	}
}
