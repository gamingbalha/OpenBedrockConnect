// Package mobile is the Android app's way into the core. gomobile turns its
// exported names into Java classes, so they use only types gomobile can bind.
package mobile

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
	"github.com/gamingbalha/OpenBedrockConnect/licences"
)

// App holds the favourites and runs their LAN worlds.
type App struct {
	sys          system
	settingsPath string
	interval     time.Duration
	updates      *core.Updates

	allowed atomic.Pointer[[]*net.IPNet] // the consoles' networks; the core asks from many goroutines

	// mu serialises all calls from Kotlin with the watch, so the watch can't
	// stop a world that was just started again. It guards everything below.
	mu       sync.Mutex
	lib      *core.Library
	eng      core.Engine
	stop     stopRule
	note     string
	stopped  []string        // the worlds that note names
	runs     map[string]*run // one per running world
	seen     int64           // when one of the allowed networks was last there
	watching bool
}

// system is what tests replace.
type system struct {
	engine func(lan func(net.IP) bool, keyDir string) core.Engine
	ifaces func() ([]iface, error)
	now    func() time.Time
}

// Open reads the data in dir. No world runs afterwards, even if some did
// before. A list that can't be read is an error, and its file is left alone.
// version is the app's own, like 1.0.4.
func Open(dir, version string) (*App, error) {
	return open(dir, version, system{
		engine: func(lan func(net.IP) bool, keyDir string) core.Engine {
			return core.NewManager(core.Options{KeyDir: keyDir, LAN: lan})
		},
		ifaces: readIfaces,
		now:    time.Now,
	})
}

func open(dir, version string, sys system) (*App, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	statePath := filepath.Join(dir, "state.json")
	st, err := core.LoadState(statePath)
	if err != nil {
		return nil, err
	}
	st.Running = nil
	a := &App{sys: sys, settingsPath: filepath.Join(dir, "settings.json"), interval: checkInterval, runs: map[string]*run{},
		updates: core.NewUpdates(filepath.Join(dir, "update.json"), "v"+version)}
	a.stop = loadStopRule(a.settingsPath)
	keyDir := filepath.Join(dir, "keys")
	a.eng = &notingEngine{Engine: sys.engine(a.isLAN, keyDir), app: a}
	a.lib = core.NewLibrary(core.LibraryConfig{Engine: a.eng, StatePath: statePath, KeyDir: keyDir, State: st})
	return a, nil
}

// notingEngine notes when worlds start. The library calls it with App.mu held,
// also for the restart after an edit.
type notingEngine struct {
	core.Engine
	app *App
}

func (e *notingEngine) Start(f core.Favourite) error {
	if err := e.Engine.Start(f); err != nil {
		return err
	}
	a := e.app
	a.runs[f.ID] = &run{since: a.unix()}
	a.note, a.stopped = "", nil
	if !a.watching {
		a.watching = true
		go a.watch()
	}
	return nil
}

func (e *notingEngine) Stop(id string) error {
	delete(e.app.runs, id)
	return e.Engine.Stop(id)
}

func (e *notingEngine) StopAll() {
	clear(e.app.runs)
	e.Engine.StopAll()
}

type stateView struct {
	SupportedVersion string          `json:"supportedVersion"`
	Note             string          `json:"note"` // why worlds stopped by themselves or could not start
	Stop             stopRule        `json:"stop"`
	Favourites       []favView       `json:"favourites"`
	Update           core.UpdateView `json:"update"`
}

type favView struct {
	core.FavouriteView
	StopsAt int64 `json:"stopsAt"` // Unix seconds, 0 while there is no end
}

// State returns everything the screens show, as JSON.
func (a *App) State() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noteJoins()
	v := stateView{SupportedVersion: core.SupportedVersion, Note: a.note, Stop: a.stop, Favourites: []favView{}, Update: a.updates.View()}
	for _, f := range a.lib.View() {
		w := favView{FavouriteView: f}
		if r := a.runs[f.ID]; r != nil {
			w.StopsAt = r.end(a.stop)
		}
		v.Favourites = append(v.Favourites, w)
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only strings, numbers and bools
	}
	return string(b)
}

// Running returns how many worlds run.
func (a *App) Running() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.runs)
}

// Create adds a favourite.
func (a *App) Create(name, host string, port int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.lib.Create(name, host, port)
	return err
}

// Edit changes a favourite and restarts its world if it runs.
func (a *App) Edit(id, name, host string, port int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.lib.Edit(id, name, host, port)
	return err
}

// Remove stops and deletes a favourite.
func (a *App) Remove(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib.Remove(id)
}

// Start shows a favourite as a LAN world in the networks the phone is in now.
func (a *App) Start(id string) error {
	return a.start(func() error { return a.lib.Start(id) })
}

// StartAll shows all favourites as LAN worlds.
func (a *App) StartAll() error {
	return a.start(a.lib.StartAll)
}

func (a *App) start(f func() error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	nets := a.nets()
	if len(nets) == 0 {
		a.note = noteNoNetwork
		return errors.New(noteNoNetwork)
	}
	a.allowed.Store(&nets)
	a.seen = a.unix()
	return f()
}

// Stop ends a favourite's LAN world.
func (a *App) Stop(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib.Stop(id)
}

// StopAll ends all LAN worlds.
func (a *App) StopAll() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib.StopAll()
}

// ExportFile returns the favourites in the format the web page uses too.
func (a *App) ExportFile() ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib.Export()
}

// ImportFile adds the favourites of an exported file and returns how many there are now.
func (a *App) ImportFile(data []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib.Import(data)
}

// SetAsk turns the questions to GitHub about newer versions, and so the notices, on or off.
func (a *App) SetAsk(on bool) error { return a.updates.SetAsk(on) }

// Licences returns the licences of the libraries in the app.
func Licences() string { return licences.Text }

// unix is the phone's clock in seconds. Go's other clock would stand still
// while the phone sleeps deeply.
func (a *App) unix() int64 { return a.sys.now().Unix() }

func (a *App) nets() []*net.IPNet {
	ifs, err := a.sys.ifaces()
	if err != nil {
		slog.Error("cannot read the phone's networks", "error", err)
	}
	return phoneNets(ifs)
}
