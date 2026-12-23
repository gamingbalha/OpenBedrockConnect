package core

import (
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// TestPhone is a fake console for a running app. OBC_PHONE is where it searches: the phone, the network's
// broadcast address, or 127.0.0.1:17551 for the emulator (adb emu redir add udp:17551:7551).
// OBC_PHONE_MINUTES repeats the search every minute for that long.
func TestPhone(t *testing.T) {
	phone := os.Getenv("OBC_PHONE")
	if phone == "" {
		t.Skip("OBC_PHONE is not set")
	}
	addr, err := net.ResolveUDPAddr("udp4", phone)
	if err != nil {
		t.Fatal(err)
	}
	route, err := net.DialUDP("udp4", nil, addr) // sends nothing, only finds this PC's address in that network
	if err != nil {
		t.Fatal(err)
	}
	self := route.LocalAddr().(*net.UDPAddr).IP
	route.Close()

	var se webrtc.SettingEngine
	se.SetIPFilter(self.Equal)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	if self.IsLoopback() {
		se.SetIncludeLoopbackCandidate(true)
		// The app only talks to its own network, where the emulator calls this PC 10.0.2.2.
		if err := se.SetICEAddressRewriteRules(webrtc.ICEAddressRewriteRule{
			External: []string{"10.0.2.2"}, AsCandidateType: webrtc.ICECandidateTypeHost, Mode: webrtc.ICEAddressRewriteReplace,
		}); err != nil {
			t.Fatal(err)
		}
	}
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))

	// search returns the first world a new console sees within 10 s, or 0.
	c := newConsole(t, net.JoinHostPort(self.String(), "0"), addr)
	search := func() (id uint64) {
		start := time.Now()
		waitFor(t, 10*time.Second, func() bool {
			for id = range c.Responses() {
				return true
			}
			return false
		})
		if id != 0 {
			names := waitForWorlds(t, c, id)
			t.Logf("%s: found %q after %v", time.Now().Format(time.TimeOnly), names[id], time.Since(start).Round(time.Millisecond))
		}
		return id
	}

	id := search()
	if id == 0 {
		t.Fatal("no world found within 10 s")
	}
	tr := readTransfer(t, joinWorld(t, c, api, id))
	t.Logf("sent to %s", net.JoinHostPort(tr.Address, strconv.Itoa(int(tr.Port))))

	minutes, _ := strconv.Atoi(os.Getenv("OBC_PHONE_MINUTES"))
	for i := range minutes {
		time.Sleep(time.Minute)
		if search() == 0 {
			t.Errorf("%s: no world found, minute %d", time.Now().Format(time.TimeOnly), i+1)
		}
	}
}
