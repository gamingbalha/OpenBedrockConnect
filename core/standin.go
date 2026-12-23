package core

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Join limits; variables so tests can change them.
var (
	joinTimeout   = 20 * time.Second
	transferGrace = 3 * time.Second
	maxJoins      = 16
	// webrtcAPI is nil in production; tests set one that allows loopback.
	webrtcAPI *webrtc.API
	// lanMDNSMode is Pion's default, so a console that gives a .local name can join. Tests switch it off.
	lanMDNSMode = ice.MulticastDNSModeQueryOnly
)

// newLANAPI makes WebRTC use and tell consoles only the addresses that lan
// allows. Loopback is included, so that lan alone decides about it too.
func newLANAPI(lan func(net.IP) bool) *webrtc.API {
	var se webrtc.SettingEngine
	se.SetIncludeLoopbackCandidate(true)
	se.SetIPFilter(lan)
	se.SetRemoteIPFilter(lan)
	se.SetICEMulticastDNSMode(lanMDNSMode)
	return webrtc.NewAPI(webrtc.WithSettingEngine(se))
}

// standInEvents reports what a stand-in server did. Either func may be nil.
type standInEvents struct {
	Transferred func()
	Hint        func(string)
}

// standIn is the tiny Bedrock server behind one LAN world. It spawns a
// joining console into an empty world and sends it to the real server with
// Minecraft's Transfer packet. No game traffic for the real server passes
// through it, and the login data a console sends is never logged or kept.
type standIn struct {
	fav    Favourite
	l      *minecraft.Listener
	guard  *joinGuard
	log    *slog.Logger
	events standInEvents

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func startStandIn(fav Favourite, sig nethernet.Signaling, key *ecdsa.PrivateKey, api *webrtc.API, log *slog.Logger, events standInEvents) (*standIn, error) {
	errLog := slog.New(newHintHandler(log.Handler(), events.Hint))
	network := minecraft.NetherNet{
		Signaling: sig,
		ListenConfig: nethernet.ListenConfig{
			Log:            log,
			AllowAnonymous: true, // consoles send no NetherNet identity
			API:            api,
			IssueServerIdentity: func(context.Context) (*nethernet.Identity, error) {
				return nethernet.ServerIdentity(key, "Open Bedrock Connect")
			},
		},
	}
	guard := &joinGuard{conns: map[net.Conn]*time.Timer{}}
	l, err := minecraft.ListenConfig{
		ErrorLog:               errLog,
		AuthenticationDisabled: true,
		MaximumPlayers:         maxJoins,
		StatusProvider:         minecraft.NewStatusProvider(fav.Name, "Open Bedrock Connect"),
	}.ListenNetwork(guardedNetwork{NetherNet: network, guard: guard}, "")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &standIn{fav: fav, l: l, guard: guard, log: log, events: events, ctx: ctx, cancel: cancel}
	s.wg.Add(1)
	go s.accept()
	return s, nil
}

func (s *standIn) accept() {
	defer s.wg.Done()
	for {
		c, err := s.l.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) && s.ctx.Err() == nil {
				s.log.Error("stand-in server stopped", "error", err)
			}
			return
		}
		s.wg.Add(1)
		go s.handle(c.(*minecraft.Conn))
	}
}

func (s *standIn) handle(c *minecraft.Conn) {
	defer s.wg.Done()
	ctx, cancel := context.WithTimeout(s.ctx, joinTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	defer c.Close()

	from := c.RemoteAddr().String()
	target := net.JoinHostPort(s.fav.Host, strconv.Itoa(s.fav.Port))
	err := c.StartGameContext(ctx, minecraft.GameData{
		WorldName:      "Open Bedrock Connect",
		PlayerGameMode: 1,
		WorldGameMode:  1,
		PlayerPosition: [3]float32{0, 100, 0},
		WorldSpawn:     protocol.BlockPos{0, 100, 0},
	})
	if err != nil {
		s.log.Debug("console left before spawning", "from", from, "error", err)
		return
	}
	if err := c.WritePacket(&packet.Transfer{Address: s.fav.Host, Port: uint16(s.fav.Port)}); err != nil {
		s.log.Debug("could not send transfer", "from", from, "error", err)
		return
	}
	if err := c.Flush(); err != nil {
		s.log.Debug("could not send transfer", "from", from, "error", err)
		return
	}
	s.log.Info("sent console to server", "from", from, "target", target)
	if s.events.Transferred != nil {
		s.events.Transferred()
	}
	// Give the console time to act on the Transfer before hanging up.
	grace, cancelGrace := context.WithTimeout(ctx, transferGrace)
	defer cancelGrace()
	go func() {
		for {
			if _, err := c.ReadPacket(); err != nil {
				cancelGrace()
				return
			}
		}
	}()
	<-grace.Done()
}

// close stops accepting and hangs up on consoles still joining.
func (s *standIn) close() error {
	var err error
	s.once.Do(func() {
		s.cancel()
		err = s.l.Close()
		s.guard.closeAll()
		s.wg.Wait()
	})
	return err
}

// joinGuard enforces joinTimeout from the moment a console's connection
// arrives, including the login phase before minecraft.Listener.Accept
// returns, and lets close() hang up on every connection, logged in or not.
// The connections themselves are passed on unwrapped, so gophertunnel still
// sees the NetherNet transport's capabilities.
type joinGuard struct {
	mu     sync.Mutex
	conns  map[net.Conn]*time.Timer
	closed bool
}

func (g *joinGuard) track(c net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		c.Close()
		return
	}
	g.conns[c] = time.AfterFunc(joinTimeout, func() {
		c.Close()
		g.mu.Lock()
		delete(g.conns, c)
		g.mu.Unlock()
	})
}

func (g *joinGuard) closeAll() {
	g.mu.Lock()
	conns := g.conns
	g.conns, g.closed = map[net.Conn]*time.Timer{}, true
	g.mu.Unlock()
	for c, t := range conns {
		t.Stop()
		c.Close()
	}
}

type guardedNetwork struct {
	minecraft.NetherNet
	guard *joinGuard
}

func (n guardedNetwork) Listen(address string) (minecraft.NetworkListener, error) {
	l, err := n.NetherNet.Listen(address)
	if err != nil {
		return nil, err
	}
	return guardedListener{NetworkListener: l, guard: n.guard}, nil
}

type guardedListener struct {
	minecraft.NetworkListener
	guard *joinGuard
}

func (l guardedListener) Accept() (net.Conn, error) {
	c, err := l.NetworkListener.Accept()
	if err == nil {
		l.guard.track(c)
	}
	return c, err
}
