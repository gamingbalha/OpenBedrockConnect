package core

import (
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// Without this every test that uses newLANAPI would open the mDNS port on the network.
func init() { lanMDNSMode = ice.MulticastDNSModeDisabled }

func onlyIPs(allowed ...string) func(net.IP) bool {
	return func(ip net.IP) bool {
		for _, a := range allowed {
			if ip.Equal(net.ParseIP(a)) {
				return true
			}
		}
		return false
	}
}

func TestManagerLANRule(t *testing.T) {
	var nobody atomic.Bool
	local := onlyIPs("127.0.0.1")
	m := NewManager(Options{ListenAddr: "127.0.0.1:0", KeyDir: t.TempDir(), Logger: quietLog,
		LAN: func(ip net.IP) bool { return !nobody.Load() && local(ip) }})
	defer m.StopAll()
	f, err := NewFavourite("Creative", "127.0.0.1", 19132)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(f); err != nil {
		t.Fatal(err)
	}
	c := newConsole(t, "127.0.0.1:0", m.lanAddr())
	waitForWorlds(t, c, uint64(f.GUID))
	if tr := readTransfer(t, joinWorld(t, c, loopbackAPI(), uint64(f.GUID))); tr.Address != "127.0.0.1" || tr.Port != 19132 {
		t.Fatalf("transfer = %+v", tr)
	}

	nobody.Store(true)
	c = newConsole(t, "127.0.0.1:0", m.lanAddr())
	time.Sleep(2500 * time.Millisecond)
	if r := c.Responses(); len(r) != 0 {
		t.Fatalf("a console outside the rule sees %d worlds", len(r))
	}
}

func gather(t *testing.T, api *webrtc.API) (*webrtc.ICEGatherer, []webrtc.ICECandidate) {
	t.Helper()
	g, err := api.NewICEGatherer(webrtc.ICEGatherOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	done := make(chan struct{})
	g.OnLocalCandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			close(done)
		}
	})
	if err := g.Gather(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("gathering did not finish")
	}
	cs, err := g.GetLocalCandidates()
	if err != nil {
		t.Fatal(err)
	}
	return g, cs
}

func TestLANAPIShowsOnlyLANAddresses(t *testing.T) {
	_, cs := gather(t, newLANAPI(onlyIPs("127.0.0.1")))
	if len(cs) != 1 || cs[0].Address != "127.0.0.1" {
		t.Fatalf("candidates = %v, want only 127.0.0.1", cs)
	}
	if _, cs := gather(t, newLANAPI(onlyIPs())); len(cs) != 0 {
		t.Fatalf("candidates = %v, want none", cs)
	}
}

func TestLANAPIIgnoresForeignCandidates(t *testing.T) {
	reached := func(allowed ...string) bool {
		sock, err := net.ListenPacket("udp", "127.0.0.2:0")
		if err != nil {
			t.Skip("this system has no 127.0.0.2: ", err)
		}
		defer sock.Close()
		api := newLANAPI(onlyIPs(allowed...))
		g, _ := gather(t, api)
		tr := api.NewICETransport(g)
		if err := tr.AddRemoteCandidate(&webrtc.ICECandidate{Foundation: "1", Priority: 1, Address: "127.0.0.2",
			Protocol: webrtc.ICEProtocolUDP, Port: uint16(sock.LocalAddr().(*net.UDPAddr).Port),
			Typ: webrtc.ICECandidateTypeHost, Component: 1}); err != nil {
			t.Fatal(err)
		}
		role := webrtc.ICERoleControlling
		go tr.Start(nil, webrtc.ICEParameters{UsernameFragment: "foreign1", Password: "foreignforeignforeign12"}, &role)
		defer tr.Stop()
		sock.SetReadDeadline(time.Now().Add(time.Second))
		_, _, err = sock.ReadFrom(make([]byte, 1500))
		return err == nil
	}
	if reached("127.0.0.1") {
		t.Error("a packet went to an address outside the rule")
	}
	if !reached("127.0.0.1", "127.0.0.2") {
		t.Error("control: no packet went to an allowed address")
	}
}
