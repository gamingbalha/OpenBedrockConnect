package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
)

// peerLifetime is how long a console's address is remembered after its last
// message, matching vanilla Minecraft and go-nethernet.
const peerLifetime = time.Minute

// Since Minecraft 1.26.70 a console sends its join messages in ReliablePackets:
// each copy must be acknowledged, and our own messages to it are repeated until
// it acknowledges them. It gives up (and crashes) when nothing acknowledges.
var resendDelays = []time.Duration{ // vanilla's, as in go-nethernet
	100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond,
	500 * time.Millisecond, 500 * time.Millisecond, 500 * time.Millisecond, 500 * time.Millisecond,
}

const (
	receivedLifetime = 15 * time.Second // well above the sum of resendDelays
	maxReceived      = 1024             // bounds memory when a peer floods us
	maxPeers         = 1024             // likewise
)

// reliableKey identifies one ReliablePacket exchanged with a peer.
type reliableKey struct{ peer, nonce, seq uint64 }

// lanMux owns the NetherNet discovery socket (UDP 7551) for every LAN world on
// this host. The library's own discovery listener can only announce one world
// per socket, and the port can only be bound once, so this multiplexer
// answers each Request once per world and routes each Message to the world
// it is addressed to.
//
// Lock rule: mu guards worlds and peers, and is never held while writing to
// the socket or calling a Notifier. Copy what is needed, then unlock.
type lanMux struct {
	conn  net.PacketConn
	log   *slog.Logger
	allow func(net.IP) bool

	nonce uint64        // in every ReliablePacket we send
	seq   atomic.Uint64 // numbers them
	done  chan struct{} // closed with the socket; stops repeats

	mu       sync.Mutex
	worlds   map[uint64]*lanWorld
	peers    map[uint64]peer
	received map[reliableKey]time.Time // recognises repeats of ReliablePackets
	pending  map[reliableKey]bool      // our ReliablePackets not acknowledged yet
	closed   bool
}

type peer struct {
	addr     net.Addr
	seen     time.Time
	reliable bool // speaks ReliablePacket (Minecraft 1.26.70+)
}

// openLAN opens the discovery socket. allow decides who is answered; nil means IsLocalSource.
func openLAN(addr string, allow func(net.IP) bool, log *slog.Logger) (*lanMux, error) {
	if allow == nil {
		allow = IsLocalSource
	}
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, err
	}
	m := &lanMux{
		conn:     conn,
		log:      log,
		allow:    allow,
		nonce:    mrand.Uint64(),
		done:     make(chan struct{}),
		worlds:   map[uint64]*lanWorld{},
		peers:    map[uint64]peer{},
		received: map[reliableKey]time.Time{},
		pending:  map[reliableKey]bool{},
	}
	go m.read()
	return m, nil
}

func (m *lanMux) addr() net.Addr { return m.conn.LocalAddr() }

func (m *lanMux) worldCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.worlds)
}

// addWorld registers a LAN world with the given network ID.
func (m *lanMux) addWorld(id uint64) (*lanWorld, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, net.ErrClosed
	}
	if _, ok := m.worlds[id]; ok {
		return nil, fmt.Errorf("a LAN world with network ID %d is already running", id)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &lanWorld{mux: m, id: id, ctx: ctx, cancel: cancel, notifiers: map[int]nethernet.Notifier{}}
	m.worlds[id] = w
	return w, nil
}

// close shuts the socket and ends every world's context.
func (m *lanMux) close() error {
	m.mu.Lock()
	if !m.closed {
		close(m.done)
	}
	m.closed = true
	worlds := m.worlds
	m.worlds = map[uint64]*lanWorld{}
	m.mu.Unlock()
	for _, w := range worlds {
		w.cancel()
	}
	return m.conn.Close()
}

// read serves the socket until it is closed. Other read errors (which can be
// transient, for example after an ICMP error) are logged and retried, so the
// LAN worlds never vanish silently.
func (m *lanMux) read() {
	buf := make([]byte, 65535)
	for {
		n, addr, err := m.conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			m.log.Error("LAN socket read failed, retrying", "error", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		m.handle(buf[:n], addr)
	}
}

func (m *lanMux) handle(b []byte, addr net.Addr) {
	defer func() {
		if r := recover(); r != nil {
			m.log.Error("LAN packet handling failed", "from", addr, "len", len(b), "panic", r)
		}
	}()
	ua, ok := addr.(*net.UDPAddr)
	if !ok || !m.allow(ua.IP) {
		m.log.Debug("dropped LAN packet from outside the home network", "from", addr)
		return
	}
	pk, sender, err := discovery.Unmarshal(b)
	if err != nil {
		m.log.Debug("undecodable LAN packet", "from", addr, "len", len(b), "error", err)
		return
	}
	switch pk := pk.(type) {
	case *discovery.RequestPacket:
		m.log.Debug("LAN request", "from", addr, "sender", sender, "len", len(b), "answered", m.answer(addr))
	case *discovery.MessagePacket:
		m.route(pk, sender, addr, false)
	case *discovery.ReliablePacket:
		m.handleReliable(pk, sender, addr)
	case *discovery.AcknowledgementPacket:
		m.mu.Lock()
		delete(m.pending, reliableKey{sender, pk.Nonce, pk.Sequence})
		m.mu.Unlock()
	}
	// Responses from other LAN worlds are of no interest here.
}

// answer sends one Response per world that has server data and returns how many.
func (m *lanMux) answer(to net.Addr) int {
	type out struct {
		id   uint64
		data []byte
	}
	m.mu.Lock()
	outs := make([]out, 0, len(m.worlds))
	for id, w := range m.worlds {
		if d := w.serverData(); d != nil {
			outs = append(outs, out{id, d})
		}
	}
	m.mu.Unlock()
	for _, o := range outs {
		m.write(&discovery.ResponsePacket{ApplicationData: o.data}, o.id, to)
	}
	return len(outs)
}

// handleReliable acknowledges every copy of a ReliablePacket for one of our
// worlds and routes its message the first time, as vanilla does.
func (m *lanMux) handleReliable(pk *discovery.ReliablePacket, sender uint64, from net.Addr) {
	if pk.Sequence == 0 || pk.SenderID != sender {
		m.log.Debug("invalid reliable LAN packet", "from", from, "sender", sender, "sequence", pk.Sequence)
		return
	}
	now := time.Now()
	k := reliableKey{sender, pk.Nonce, pk.Sequence}
	m.mu.Lock()
	_, ours := m.worlds[pk.RecipientID]
	first := ours && m.receiveLocked(k, now)
	m.mu.Unlock()
	if !ours {
		return
	}
	m.write(&discovery.AcknowledgementPacket{RecipientID: sender, Nonce: pk.Nonce, Sequence: pk.Sequence}, pk.RecipientID, from)
	if first {
		msg := pk.Message
		msg.RecipientID = pk.RecipientID // the world that acknowledged it
		m.route(&msg, sender, from, true)
	}
}

// receiveLocked remembers a ReliablePacket and reports whether it is new. mu must be held.
func (m *lanMux) receiveLocked(k reliableKey, now time.Time) bool {
	for old, t := range m.received {
		if now.Sub(t) > receivedLifetime {
			delete(m.received, old)
		}
	}
	if _, seen := m.received[k]; seen {
		return false
	}
	if len(m.received) >= maxReceived { // forget the oldest so one flooding peer can't block others
		oldest, oldestTime := k, now
		for other, t := range m.received {
			if !t.After(oldestTime) {
				oldest, oldestTime = other, t
			}
		}
		delete(m.received, oldest)
	}
	m.received[k] = now
	return true
}

func (m *lanMux) route(pk *discovery.MessagePacket, sender uint64, from net.Addr, reliable bool) {
	now := time.Now()
	m.mu.Lock()
	if sender != 0 {
		m.forgetOldPeersLocked(now)
		p, known := m.peers[sender]
		if !known && len(m.peers) >= maxPeers {
			m.forgetOldestPeerLocked()
		}
		m.peers[sender] = peer{addr: from, seen: now, reliable: reliable || p.reliable}
	}
	w := m.worlds[pk.RecipientID]
	m.mu.Unlock()
	if w == nil || pk.Data == "Ping" || pk.Data == "" {
		return
	}
	s := &nethernet.Signal{}
	if err := s.UnmarshalText([]byte(pk.Data)); err != nil {
		m.log.Debug("undecodable LAN signal", "from", from, "error", err)
		return
	}
	s.NetworkID = strconv.FormatUint(sender, 10)
	w.notify(s)
}

func (m *lanMux) forgetOldPeersLocked(now time.Time) {
	for id, p := range m.peers {
		if now.Sub(p.seen) >= peerLifetime {
			delete(m.peers, id)
		}
	}
}

func (m *lanMux) forgetOldestPeerLocked() {
	var oldest uint64
	var seen time.Time
	for id, p := range m.peers {
		if seen.IsZero() || p.seen.Before(seen) {
			oldest, seen = id, p.seen
		}
	}
	delete(m.peers, oldest)
}

func (m *lanMux) peer(id uint64) (peer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forgetOldPeersLocked(time.Now())
	p, ok := m.peers[id]
	return p, ok
}

func (m *lanMux) write(pk discovery.Packet, sender uint64, to net.Addr) error {
	return m.writeRaw(discovery.Marshal(pk, sender), to)
}

func (m *lanMux) writeRaw(b []byte, to net.Addr) error {
	_, err := m.conn.WriteTo(b, to)
	if err != nil && !errors.Is(err, net.ErrClosed) {
		m.log.Debug("LAN write failed", "to", to, "error", err)
	}
	return err
}

// writeReliable sends msg in a ReliablePacket and repeats it in the background
// until the peer acknowledges it or vanilla's repeats run out.
func (m *lanMux) writeReliable(msg *discovery.MessagePacket, sender uint64, to net.Addr) error {
	k := reliableKey{msg.RecipientID, m.nonce, m.seq.Add(1)}
	b := discovery.Marshal(&discovery.ReliablePacket{
		RecipientID: msg.RecipientID, Nonce: k.nonce, Sequence: k.seq, SenderID: sender, Message: *msg,
	}, sender)
	m.mu.Lock()
	m.pending[k] = true
	m.mu.Unlock()
	if err := m.writeRaw(b, to); err != nil {
		m.mu.Lock()
		delete(m.pending, k)
		m.mu.Unlock()
		return err
	}
	go m.resend(k, b, to)
	return nil
}

func (m *lanMux) resend(k reliableKey, b []byte, to net.Addr) {
	defer func() {
		m.mu.Lock()
		delete(m.pending, k)
		m.mu.Unlock()
	}()
	for _, d := range resendDelays {
		select {
		case <-m.done:
			return
		case <-time.After(d):
		}
		m.mu.Lock()
		waiting := m.pending[k]
		m.mu.Unlock()
		if !waiting {
			return
		}
		m.writeRaw(b, to)
	}
}

// lanWorld is one LAN world on the shared socket. It is the NetherNet
// signaling channel for that world's stand-in server.
type lanWorld struct {
	mux    *lanMux
	id     uint64
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	data      []byte
	notifiers map[int]nethernet.Notifier
	next      int
}

var _ nethernet.Signaling = (*lanWorld)(nil)

func (w *lanWorld) setServerData(d *discovery.ServerData) {
	b, err := d.MarshalBinary()
	if err != nil {
		w.mux.log.Error("cannot encode LAN world data", "error", err)
		return
	}
	w.mu.Lock()
	w.data = b
	w.mu.Unlock()
}

func (w *lanWorld) serverData() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.data
}

// remove takes the world off the LAN. Safe to call more than once.
func (w *lanWorld) remove() {
	w.mux.mu.Lock()
	if w.mux.worlds[w.id] == w {
		delete(w.mux.worlds, w.id)
	}
	w.mux.mu.Unlock()
	w.cancel()
}

func (w *lanWorld) notify(s *nethernet.Signal) {
	w.mu.Lock()
	ns := make([]nethernet.Notifier, 0, len(w.notifiers))
	for _, n := range w.notifiers {
		ns = append(ns, n)
	}
	w.mu.Unlock()
	for _, n := range ns {
		n.NotifySignal(s)
	}
}

// Signal sends a signal to the console with network ID s.NetworkID.
func (w *lanWorld) Signal(ctx context.Context, s *nethernet.Signal) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := w.ctx.Err(); err != nil {
		return net.ErrClosed
	}
	id, err := strconv.ParseUint(s.NetworkID, 10, 64)
	if err != nil {
		return fmt.Errorf("parse network ID: %w", err)
	}
	p, ok := w.mux.peer(id)
	if !ok {
		return fmt.Errorf("no address known for network ID %d", id)
	}
	msg := &discovery.MessagePacket{RecipientID: id, Data: s.String()}
	if p.reliable {
		return w.mux.writeReliable(msg, w.id, p.addr)
	}
	return w.mux.write(msg, w.id, p.addr)
}

// Notify subscribes n to incoming signals for this world.
func (w *lanWorld) Notify(n nethernet.Notifier) func() {
	w.mu.Lock()
	i := w.next
	w.next++
	w.notifiers[i] = n
	w.mu.Unlock()
	return sync.OnceFunc(func() {
		w.mu.Lock()
		delete(w.notifiers, i)
		w.mu.Unlock()
	})
}

func (w *lanWorld) Context() context.Context { return w.ctx }

func (w *lanWorld) Credentials(context.Context) (*nethernet.Credentials, error) {
	if w.ctx.Err() != nil {
		return nil, net.ErrClosed
	}
	return nil, nil
}

func (w *lanWorld) NetworkID() string { return strconv.FormatUint(w.id, 10) }

// PongData is part of nethernet.Signaling; server data is set with
// setServerData instead.
func (w *lanWorld) PongData([]byte) {}
