package core

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	mrand "math/rand/v2"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// loopbackAPI keeps WebRTC on 127.0.0.1 in tests. With a port open on the
// network, Windows Firewall asks the user about core.test.exe at every run.
func loopbackAPI() *webrtc.API {
	var se webrtc.SettingEngine
	se.SetIncludeLoopbackCandidate(true)
	se.SetIPFilter(net.IP.IsLoopback)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	return webrtc.NewAPI(webrtc.WithSettingEngine(se))
}

// useLoopbackWebRTC points the stand-in servers at the loopback API for one test.
func useLoopbackWebRTC(t *testing.T) {
	t.Helper()
	old := webrtcAPI
	webrtcAPI = loopbackAPI()
	t.Cleanup(func() { webrtcAPI = old })
}

func testKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newConsole is a NetherNet client at the address bind that looks for LAN worlds on lan.
func newConsole(t *testing.T, bind string, lan net.Addr) *discovery.Listener {
	t.Helper()
	l, err := discovery.ListenConfig{NetworkID: mrand.Uint64(), BroadcastAddress: lan.(*net.UDPAddr), Log: quietLog}.Listen(bind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// waitForWorlds waits until the console has seen all ids and returns their names.
func waitForWorlds(t *testing.T, c *discovery.Listener, ids ...uint64) map[uint64]string {
	t.Helper()
	names := map[uint64]string{}
	waitFor(t, 6*time.Second, func() bool {
		for id, b := range c.Responses() {
			var sd discovery.ServerData
			if sd.UnmarshalBinary(b) == nil {
				names[id] = sd.ServerName
			}
		}
		for _, id := range ids {
			if _, ok := names[id]; !ok {
				return false
			}
		}
		return true
	})
	for _, id := range ids {
		if _, ok := names[id]; !ok {
			t.Fatalf("console did not see world %d (saw %v)", id, names)
		}
	}
	return names
}

// lanDialNetwork lets the gophertunnel client dial a LAN world. Its login
// check wants a resolvable "host:port" server address, while NetherNet wants
// the bare network ID (often larger than a port), so the test dials a
// placeholder address and this network dials the world ID instead.
type lanDialNetwork struct {
	minecraft.NetherNet
	worldID string
}

func (n lanDialNetwork) DialContext(ctx context.Context, _ string) (net.Conn, error) {
	return n.NetherNet.DialContext(ctx, n.worldID)
}

// DialContextIdentity is what gophertunnel ≥1.64 calls; with no token it uses a
// self-signed identity, like the vanilla client on LAN.
func (n lanDialNetwork) DialContextIdentity(ctx context.Context, _ string, token string, key *ecdsa.PrivateKey) (net.Conn, error) {
	return n.NetherNet.DialContextIdentity(ctx, n.worldID, token, key)
}

// joinWorld dials a LAN world as a console and returns the game connection.
func joinWorld(t *testing.T, c *discovery.Listener, api *webrtc.API, worldID uint64) *minecraft.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	network := lanDialNetwork{
		NetherNet: minecraft.NetherNet{Signaling: c, Dialer: nethernet.Dialer{API: api, Log: quietLog}},
		worldID:   strconv.FormatUint(worldID, 10),
	}
	conn, err := minecraft.Dialer{IdentityData: login.IdentityData{DisplayName: "Tester"}}.DialContextNetwork(ctx,
		network, "127.0.0.1:19132")
	if err != nil {
		t.Fatalf("join world %d: %v", worldID, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// readTransfer reads packets until a Transfer arrives.
func readTransfer(t *testing.T, conn *minecraft.Conn) *packet.Transfer {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		pk, err := conn.ReadPacket()
		if err != nil {
			t.Fatalf("no Transfer packet: %v", err)
		}
		if tr, ok := pk.(*packet.Transfer); ok {
			return tr
		}
	}
}
