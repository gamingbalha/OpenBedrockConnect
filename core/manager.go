package core

import (
	"fmt"
	"log/slog"
	"net"
	"sort"
	"sync"

	"github.com/pion/webrtc/v4"
)

// Options configures a Manager.
type Options struct {
	ListenAddr string // LAN discovery address, default ":7551"
	KeyDir     string // where server identity keys are kept (required)
	Logger     *slog.Logger
	// LAN reports whether an address belongs to the consoles' network. It decides who may search and join,
	// and which of this device's addresses consoles are told. It is asked again for every packet and join,
	// from several goroutines. nil keeps IsLocalSource for packets and all addresses for joins.
	LAN func(net.IP) bool
}

// Manager runs any number of emulators, one per favourite, all sharing one
// LAN socket. The socket is open only while at least one emulator runs.
//
// Lock rule: opMu serialises Start/Stop/StopAll. mu guards running and lan
// and is never held while stopping an emulator or closing the socket.
type Manager struct {
	opts Options
	log  *slog.Logger
	api  *webrtc.API // nil without a LAN rule

	opMu    sync.Mutex
	mu      sync.Mutex
	running map[string]*Emulator
	lan     *lanMux
}

func NewManager(opts Options) *Manager {
	if opts.ListenAddr == "" {
		opts.ListenAddr = ":7551"
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	m := &Manager{opts: opts, log: opts.Logger, running: map[string]*Emulator{}}
	if opts.LAN != nil {
		m.api = newLANAPI(opts.LAN)
	}
	return m
}

// Start shows fav as a LAN world. The real server does not need to be
// reachable: the world appears anyway and the card fills in when it answers.
func (m *Manager) Start(fav Favourite) error {
	if err := fav.Validate(); err != nil {
		return err
	}
	if fav.GUID <= 0 {
		return fmt.Errorf("%q has no network ID", fav.Name)
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	_, dup := m.running[fav.ID]
	lan := m.lan
	m.mu.Unlock()
	if dup {
		return fmt.Errorf("%q is already running", fav.Name)
	}
	opened := false
	if lan == nil {
		var err error
		if lan, err = openLAN(m.opts.ListenAddr, m.opts.LAN, m.log); err != nil {
			_, port, _ := net.SplitHostPort(m.opts.ListenAddr)
			return fmt.Errorf("UDP port %s is already in use on this device (is Minecraft running here?): %w", port, err)
		}
		opened = true
	}
	api := m.api
	if api == nil {
		api = webrtcAPI
	}
	e, err := startEmulator(fav, lan, m.opts.KeyDir, api, m.log)
	if err != nil {
		if opened {
			lan.close()
		}
		return err
	}
	m.mu.Lock()
	m.lan = lan
	m.running[fav.ID] = e
	m.mu.Unlock()
	m.log.Info("LAN world started", "name", fav.Name, "target", e.target())
	return nil
}

// Stop removes the LAN world for a favourite.
func (m *Manager) Stop(favID string) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	e, ok := m.running[favID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("favourite %s is not running", favID)
	}
	delete(m.running, favID)
	lan := m.takeLANIfIdleLocked()
	m.mu.Unlock()

	e.stop()
	if lan != nil {
		lan.close()
	}
	m.log.Info("LAN world stopped", "name", e.fav.Name)
	return nil
}

// StopAll removes every LAN world and frees the LAN port.
func (m *Manager) StopAll() {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	all := m.running
	m.running = map[string]*Emulator{}
	lan := m.takeLANIfIdleLocked()
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, e := range all {
		wg.Add(1)
		go func() { defer wg.Done(); e.stop() }()
	}
	wg.Wait()
	if lan != nil {
		lan.close()
	}
}

func (m *Manager) takeLANIfIdleLocked() *lanMux {
	if len(m.running) > 0 {
		return nil
	}
	lan := m.lan
	m.lan = nil
	return lan
}

// List returns a snapshot of all running emulators, sorted by name.
func (m *Manager) List() []EmulatorInfo {
	m.mu.Lock()
	es := make([]*Emulator, 0, len(m.running))
	for _, e := range m.running {
		es = append(es, e)
	}
	m.mu.Unlock()
	out := make([]EmulatorInfo, 0, len(es))
	for _, e := range es {
		out = append(out, e.Info())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// lanAddr is the bound LAN address, or nil while nothing runs (for tests).
func (m *Manager) lanAddr() net.Addr {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lan == nil {
		return nil
	}
	return m.lan.addr()
}
