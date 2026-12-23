package core

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	mrand "math/rand/v2"
	"net"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
)

var quietLog = testLogger()

func testLogger() *slog.Logger {
	if os.Getenv("OBC_TEST_LOG") != "" {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestLAN(t *testing.T) *lanMux {
	t.Helper()
	m, err := openLAN("127.0.0.1:0", nil, quietLog)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.close() })
	return m
}

func addTestWorld(t *testing.T, m *lanMux, id uint64, name string) *lanWorld {
	t.Helper()
	w, err := m.addWorld(id)
	if err != nil {
		t.Fatal(err)
	}
	if name != "" {
		w.setServerData(&discovery.ServerData{ServerName: name, LevelName: name, ConnectionType: 4})
	}
	return w
}

// lanClient plays a console on loopback.
type lanClient struct {
	t    *testing.T
	conn *net.UDPConn
	id   uint64
	to   net.Addr
}

func newLANClient(t *testing.T, m *lanMux) *lanClient {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &lanClient{t: t, conn: c, id: mrand.Uint64(), to: m.addr()}
}

func (c *lanClient) sendRaw(b []byte) {
	c.t.Helper()
	if _, err := c.conn.WriteTo(b, c.to); err != nil {
		c.t.Fatal(err)
	}
}

func (c *lanClient) send(pk discovery.Packet) { c.sendRaw(discovery.Marshal(pk, c.id)) }

// recv returns the next decodable packet and its sender, or ok=false after d.
func (c *lanClient) recv(d time.Duration) (pk discovery.Packet, sender uint64, ok bool) {
	buf := make([]byte, 65535)
	deadline := time.Now().Add(d)
	for {
		c.conn.SetReadDeadline(deadline)
		n, _, err := c.conn.ReadFrom(buf)
		if err != nil {
			return nil, 0, false
		}
		pk, sender, err := discovery.Unmarshal(buf[:n])
		if err == nil {
			return pk, sender, true
		}
	}
}

func (c *lanClient) responses(want int, d time.Duration) map[uint64]string {
	c.t.Helper()
	got := map[uint64]string{}
	for len(got) < want {
		pk, sender, ok := c.recv(d)
		if !ok {
			break
		}
		r, isResp := pk.(*discovery.ResponsePacket)
		if !isResp {
			continue
		}
		var sd discovery.ServerData
		if err := sd.UnmarshalBinary(r.ApplicationData); err != nil {
			c.t.Fatalf("response from %d: %v", sender, err)
		}
		got[sender] = sd.ServerName
	}
	return got
}

type recordingNotifier struct {
	mu      sync.Mutex
	signals []*nethernet.Signal
}

func (r *recordingNotifier) NotifySignal(s *nethernet.Signal) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signals = append(r.signals, s)
	return true
}

func (r *recordingNotifier) all() []*nethernet.Signal {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*nethernet.Signal(nil), r.signals...)
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) bool {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

func TestLANAnswersRequestPerWorld(t *testing.T) {
	m := newTestLAN(t)
	addTestWorld(t, m, 101, "Creative")
	addTestWorld(t, m, 202, "Survival")
	c := newLANClient(t, m)
	c.send(&discovery.RequestPacket{})
	got := c.responses(2, time.Second)
	if len(got) != 2 || got[101] != "Creative" || got[202] != "Survival" {
		t.Fatalf("responses %v", got)
	}
}

func TestLANSkipsWorldWithoutServerData(t *testing.T) {
	m := newTestLAN(t)
	addTestWorld(t, m, 101, "Creative")
	addTestWorld(t, m, 202, "")
	c := newLANClient(t, m)
	c.send(&discovery.RequestPacket{})
	got := c.responses(2, 300*time.Millisecond)
	if len(got) != 1 || got[101] != "Creative" {
		t.Fatalf("responses %v", got)
	}
}

func offerSignal(conn uint64) string {
	return (&nethernet.Signal{Type: nethernet.SignalTypeOffer, ConnectionID: conn, Data: "v=0"}).String()
}

func TestLANRoutesMessageByRecipient(t *testing.T) {
	m := newTestLAN(t)
	w1 := addTestWorld(t, m, 101, "A")
	w2 := addTestWorld(t, m, 202, "B")
	n1, n2 := &recordingNotifier{}, &recordingNotifier{}
	w1.Notify(n1)
	w2.Notify(n2)
	c := newLANClient(t, m)
	c.send(&discovery.MessagePacket{RecipientID: 202, Data: offerSignal(7)})
	if !waitFor(t, time.Second, func() bool { return len(n2.all()) == 1 }) {
		t.Fatal("world 202 got no signal")
	}
	s := n2.all()[0]
	if s.ConnectionID != 7 || s.NetworkID != strconv.FormatUint(c.id, 10) {
		t.Fatalf("signal %+v", s)
	}
	time.Sleep(100 * time.Millisecond)
	if len(n1.all()) != 0 {
		t.Fatal("world 101 got a signal meant for 202")
	}
}

func TestLANIgnoresPingMessages(t *testing.T) {
	m := newTestLAN(t)
	w := addTestWorld(t, m, 101, "A")
	n := &recordingNotifier{}
	w.Notify(n)
	c := newLANClient(t, m)
	c.send(&discovery.MessagePacket{RecipientID: 101, Data: "Ping"})
	c.send(&discovery.MessagePacket{RecipientID: 101, Data: ""})
	time.Sleep(200 * time.Millisecond)
	if len(n.all()) != 0 {
		t.Fatalf("got %d signals", len(n.all()))
	}
}

func TestLANSignalRepliesToSender(t *testing.T) {
	m := newTestLAN(t)
	w := addTestWorld(t, m, 202, "B")
	n := &recordingNotifier{}
	w.Notify(n)
	c := newLANClient(t, m)
	c.send(&discovery.MessagePacket{RecipientID: 202, Data: offerSignal(7)})
	if !waitFor(t, time.Second, func() bool { return len(n.all()) == 1 }) {
		t.Fatal("no signal")
	}
	ctx := context.Background()
	err := w.Signal(ctx, &nethernet.Signal{Type: nethernet.SignalTypeAnswer, ConnectionID: 7, Data: "x", NetworkID: strconv.FormatUint(c.id, 10)})
	if err != nil {
		t.Fatal(err)
	}
	pk, sender, ok := c.recv(time.Second)
	if !ok {
		t.Fatal("no reply")
	}
	msg, isMsg := pk.(*discovery.MessagePacket)
	if !isMsg || sender != 202 || msg.RecipientID != c.id {
		t.Fatalf("got %T from %d: %+v", pk, sender, pk)
	}
	if err := w.Signal(ctx, &nethernet.Signal{Type: nethernet.SignalTypeAnswer, ConnectionID: 8, NetworkID: "999"}); err == nil {
		t.Fatal("Signal to an unknown network ID succeeded")
	}
}

// A device that sends under ever new IDs must not slow the worlds down, nor push out a console that just spoke.
func TestLANLimitsRememberedPeers(t *testing.T) {
	m := newTestLAN(t)
	from := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5000}
	var id uint64
	for id = 1; id <= maxPeers+50; id++ {
		m.handle(discovery.Marshal(&discovery.MessagePacket{RecipientID: 1, Data: "Ping"}, id), from)
	}
	if _, ok := m.peer(id - 1); !ok {
		t.Error("the last sender was forgotten")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.peers) > maxPeers {
		t.Errorf("%d peers remembered, want at most %d", len(m.peers), maxPeers)
	}
}

func TestLANDropsNonLocalSources(t *testing.T) {
	m := newTestLAN(t)
	m.allow = func(net.IP) bool { return false }
	addTestWorld(t, m, 101, "A")
	c := newLANClient(t, m)
	c.send(&discovery.RequestPacket{})
	if got := c.responses(1, 300*time.Millisecond); len(got) != 0 {
		t.Fatalf("answered a non-local source: %v", got)
	}
}

func TestLANSurvivesGarbage(t *testing.T) {
	m := newTestLAN(t)
	addTestWorld(t, m, 101, "A")
	c := newLANClient(t, m)
	r64, r2000 := make([]byte, 64), make([]byte, 2000)
	rand.Read(r64)
	rand.Read(r2000)
	for _, b := range [][]byte{[]byte("hello"), r64, {}, r2000} {
		c.sendRaw(b)
	}
	c.send(&discovery.RequestPacket{})
	if got := c.responses(1, time.Second); got[101] != "A" {
		t.Fatalf("no answer after garbage: %v", got)
	}
}

func TestLANRemoveWorld(t *testing.T) {
	m := newTestLAN(t)
	w1 := addTestWorld(t, m, 101, "A")
	w2 := addTestWorld(t, m, 202, "B")
	if _, err := m.addWorld(101); err == nil {
		t.Fatal("duplicate world ID accepted")
	}
	w1.remove()
	w1.remove()
	select {
	case <-w1.Context().Done():
	default:
		t.Fatal("removed world's context not done")
	}
	c := newLANClient(t, m)
	c.send(&discovery.RequestPacket{})
	if got := c.responses(2, 300*time.Millisecond); len(got) != 1 || got[202] != "B" {
		t.Fatalf("responses after remove %v", got)
	}
	if _, err := m.addWorld(101); err != nil {
		t.Fatalf("re-adding a removed ID: %v", err)
	}
	if m.worldCount() != 2 {
		t.Fatalf("worldCount %d", m.worldCount())
	}
	m.close()
	select {
	case <-w2.Context().Done():
	default:
		t.Fatal("world context not done after mux close")
	}
}

type panicNotifier struct{}

func (panicNotifier) NotifySignal(*nethernet.Signal) bool { panic("boom") }

func TestLANSurvivesPanickingNotifier(t *testing.T) {
	m := newTestLAN(t)
	w := addTestWorld(t, m, 101, "A")
	w.Notify(panicNotifier{})
	c := newLANClient(t, m)
	c.send(&discovery.MessagePacket{RecipientID: 101, Data: offerSignal(7)})
	c.send(&discovery.RequestPacket{})
	if got := c.responses(1, time.Second); got[101] != "A" {
		t.Fatalf("no answer after a panicking notifier: %v", got)
	}
}

func TestLANRequestLogShowsSenderAndLength(t *testing.T) {
	rec := &recordHandler{}
	m, err := openLAN("127.0.0.1:0", nil, slog.New(rec))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.close() })
	addTestWorld(t, m, 101, "A")
	c := newLANClient(t, m)
	c.send(&discovery.RequestPacket{})
	c.responses(1, time.Second)
	var attrs map[string]string
	waitFor(t, time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		for _, r := range rec.recs {
			if r.Message == "LAN request" {
				attrs = map[string]string{}
				r.Attrs(func(a slog.Attr) bool { attrs[a.Key] = a.Value.String(); return true })
				return true
			}
		}
		return false
	})
	if attrs["sender"] != strconv.FormatUint(c.id, 10) || attrs["len"] == "" || attrs["len"] == "0" || attrs["answered"] != "1" {
		t.Fatalf("LAN request log attrs %v", attrs)
	}
}

// Minecraft 1.26.70+ sends its join messages in ReliablePackets and gives up
// (crashing) when they are not acknowledged.
func TestLANAcknowledgesReliableAndHandlesItOnce(t *testing.T) {
	m := newTestLAN(t)
	w := addTestWorld(t, m, 202, "B")
	n := &recordingNotifier{}
	w.Notify(n)
	c := newLANClient(t, m)
	rel := &discovery.ReliablePacket{RecipientID: 202, Nonce: 55, Sequence: 1, SenderID: c.id,
		Message: discovery.MessagePacket{RecipientID: 202, Data: offerSignal(7)}}
	for i := 0; i < 2; i++ { // the second is a repeat, as when an acknowledgement is lost
		c.send(rel)
		pk, sender, ok := c.recv(time.Second)
		ack, isAck := pk.(*discovery.AcknowledgementPacket)
		if !ok || !isAck || sender != 202 || ack.RecipientID != c.id || ack.Nonce != 55 || ack.Sequence != 1 {
			t.Fatalf("send %d: got %T from %d: %+v", i+1, pk, sender, pk)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := n.all(); len(got) != 1 || got[0].ConnectionID != 7 {
		t.Fatalf("signals %+v, want the offer once", got)
	}

	// Not for one of our worlds, sequence 0, or a mismatched sender: no acknowledgement.
	for _, bad := range []*discovery.ReliablePacket{
		{RecipientID: 999, Nonce: 55, Sequence: 2, SenderID: c.id},
		{RecipientID: 202, Nonce: 55, Sequence: 0, SenderID: c.id},
		{RecipientID: 202, Nonce: 55, Sequence: 3, SenderID: c.id + 1},
	} {
		bad.Message = discovery.MessagePacket{RecipientID: bad.RecipientID, Data: offerSignal(8)}
		c.send(bad)
		if pk, _, ok := c.recv(200 * time.Millisecond); ok {
			t.Fatalf("answered bad reliable packet %+v with %T", bad, pk)
		}
	}
}

func TestLANSignalsReliablyUntilAcknowledged(t *testing.T) {
	m := newTestLAN(t)
	w := addTestWorld(t, m, 202, "B")
	w.Notify(&recordingNotifier{})
	c := newLANClient(t, m)
	c.send(&discovery.ReliablePacket{RecipientID: 202, Nonce: 55, Sequence: 1, SenderID: c.id,
		Message: discovery.MessagePacket{RecipientID: 202, Data: offerSignal(7)}})
	if pk, _, _ := c.recv(time.Second); pk == nil {
		t.Fatal("no acknowledgement")
	}
	s := &nethernet.Signal{Type: nethernet.SignalTypeAnswer, ConnectionID: 7, Data: "x", NetworkID: strconv.FormatUint(c.id, 10)}
	if err := w.Signal(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	var first *discovery.ReliablePacket
	for i := 0; i < 2; i++ { // the original and, unacknowledged, a repeat
		pk, sender, ok := c.recv(time.Second)
		rel, isRel := pk.(*discovery.ReliablePacket)
		if !ok || !isRel || sender != 202 || rel.RecipientID != c.id || rel.SenderID != 202 || rel.Sequence == 0 || rel.Message.Data != s.String() {
			t.Fatalf("packet %d: got %T from %d: %+v", i+1, pk, sender, pk)
		}
		if first == nil {
			first = rel
		} else if rel.Nonce != first.Nonce || rel.Sequence != first.Sequence {
			t.Fatalf("repeat %+v differs from %+v", rel, first)
		}
	}
	c.send(&discovery.AcknowledgementPacket{RecipientID: 202, Nonce: first.Nonce, Sequence: first.Sequence})
	time.Sleep(50 * time.Millisecond) // a repeat may already be on its way
	for {
		pk, _, ok := c.recv(700 * time.Millisecond)
		if !ok {
			break
		}
		if _, isRel := pk.(*discovery.ReliablePacket); isRel {
			// allowed only right after the acknowledgement; a later one means it was ignored
			if pk2, _, ok2 := c.recv(700 * time.Millisecond); ok2 {
				t.Fatalf("still repeating after the acknowledgement: %T", pk2)
			}
			break
		}
	}
}
