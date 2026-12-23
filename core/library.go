package core

import (
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
)

// Engine runs LAN worlds; *Manager satisfies it.
type Engine interface {
	Start(Favourite) error
	Stop(id string) error
	StopAll()
	List() []EmulatorInfo
}

// ErrNoSuchServer means that no favourite has the given ID.
var ErrNoSuchServer = errors.New("no such server")

var errNotSaved = errors.New("could not save") // the log has the details

// InputError means that the user typed or chose something wrong.
type InputError struct{ Err error }

func (e *InputError) Error() string { return e.Err.Error() }
func (e *InputError) Unwrap() error { return e.Err }

// LibraryConfig wires a Library.
type LibraryConfig struct {
	Engine      Engine
	StatePath   string
	KeyDir      string
	State       State
	StartErrors map[string]string // favourite ID → why it failed to start
	Log         *slog.Logger
}

// Library is the list of favourites and the rules for changing it. The web
// page and the Android app share it. It is safe for concurrent use and saves
// the state file after every change.
type Library struct {
	cfg LibraryConfig

	// mu guards state and startErrors, and serialises engine calls with saves.
	mu          sync.Mutex
	state       State
	startErrors map[string]string
}

// FavouriteView is a favourite with what is known about its LAN world.
type FavouriteView struct {
	Favourite
	Running    bool          `json:"running"`
	StartError string        `json:"startError"`
	Info       *EmulatorInfo `json:"info"`
}

func NewLibrary(cfg LibraryConfig) *Library {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	errs := map[string]string{}
	maps.Copy(errs, cfg.StartErrors)
	return &Library{cfg: cfg, state: cfg.State, startErrors: errs}
}

// View returns all favourites in their saved order, never nil.
func (l *Library) View() []FavouriteView {
	infos := map[string]EmulatorInfo{}
	for _, i := range l.cfg.Engine.List() {
		infos[i.FavouriteID] = i
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	favs := make([]FavouriteView, 0, len(l.state.Favourites))
	for _, f := range l.state.Favourites {
		v := FavouriteView{Favourite: f, StartError: l.startErrors[f.ID]}
		if i, ok := infos[f.ID]; ok {
			v.Running, v.Info = true, &i
		}
		favs = append(favs, v)
	}
	return favs
}

// writeLocked writes the state file; l.mu must be held.
func (l *Library) writeLocked() error {
	err := SaveState(l.cfg.StatePath, l.state)
	if err != nil {
		l.cfg.Log.Error("cannot save state", "error", err)
	}
	return err
}

// saveLocked is writeLocked with a plain reason for the user.
func (l *Library) saveLocked() error {
	if l.writeLocked() != nil {
		return errNotSaved
	}
	return nil
}

func (l *Library) findLocked(id string) (int, error) {
	i := slices.IndexFunc(l.state.Favourites, func(f Favourite) bool { return f.ID == id })
	if i < 0 {
		return i, ErrNoSuchServer
	}
	return i, nil
}

func (l *Library) setRunningLocked(id string, on bool) {
	l.state.Running = slices.DeleteFunc(l.state.Running, func(x string) bool { return x == id })
	if on {
		l.state.Running = append(l.state.Running, id)
	}
}

func (l *Library) isRunning(id string) bool {
	return slices.ContainsFunc(l.cfg.Engine.List(), func(i EmulatorInfo) bool { return i.FavouriteID == id })
}

// startLocked starts f and records the outcome; l.mu must be held.
func (l *Library) startLocked(f Favourite) error {
	if err := l.cfg.Engine.Start(f); err != nil {
		l.startErrors[f.ID] = err.Error()
		return err
	}
	delete(l.startErrors, f.ID)
	l.setRunningLocked(f.ID, true)
	return l.writeLocked()
}

// Create adds a favourite.
func (l *Library) Create(name, host string, port int) (Favourite, error) {
	f, err := NewFavourite(name, host, port)
	if err != nil {
		return Favourite{}, &InputError{err}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state.Favourites = append(l.state.Favourites, f)
	return f, l.saveLocked()
}

// Edit changes a favourite but keeps its ID and GUID. A running world is restarted.
func (l *Library) Edit(id, name, host string, port int) (Favourite, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, err := l.findLocked(id)
	if err != nil {
		return Favourite{}, err
	}
	f := l.state.Favourites[i]
	f.Name, f.Host, f.Port = strings.TrimSpace(name), strings.TrimSpace(host), port
	if err := f.Validate(); err != nil {
		return Favourite{}, &InputError{err}
	}
	l.state.Favourites[i] = f
	if err := l.saveLocked(); err != nil {
		return Favourite{}, err
	}
	if l.isRunning(id) {
		l.cfg.Engine.Stop(id)
		if err := l.startLocked(f); err != nil {
			return f, errors.New("saved, but restarting failed: " + err.Error())
		}
	}
	return f, nil
}

// Remove stops a favourite, forgets it and deletes its key file.
func (l *Library) Remove(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, err := l.findLocked(id)
	if err != nil {
		return err
	}
	if l.isRunning(id) {
		l.cfg.Engine.Stop(id)
	}
	l.state.Favourites = slices.Delete(l.state.Favourites, i, i+1)
	l.setRunningLocked(id, false)
	delete(l.startErrors, id)
	if err := l.saveLocked(); err != nil {
		return err
	}
	if err := os.Remove(KeyPath(l.cfg.KeyDir, id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.cfg.Log.Warn("could not delete identity key", "error", err)
	}
	return nil
}

// Start shows a favourite as a LAN world. It returns nil when it already runs.
func (l *Library) Start(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, err := l.findLocked(id)
	if err != nil || l.isRunning(id) {
		return err
	}
	return l.startLocked(l.state.Favourites[i])
}

// Stop ends a favourite's LAN world. It returns nil when it doesn't run.
func (l *Library) Stop(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.findLocked(id); err != nil {
		return err
	}
	if l.isRunning(id) {
		l.cfg.Engine.Stop(id)
	}
	l.setRunningLocked(id, false)
	delete(l.startErrors, id)
	return l.saveLocked()
}

// StartAll tries every favourite and reports all failures in one error.
func (l *Library) StartAll() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var failed []string
	for _, f := range l.state.Favourites {
		if l.isRunning(f.ID) {
			continue
		}
		if err := l.startLocked(f); err != nil {
			failed = append(failed, f.Name+": "+err.Error())
		}
	}
	if failed != nil {
		return errors.New(strings.Join(failed, "; "))
	}
	return nil
}

// StopAll ends all LAN worlds.
func (l *Library) StopAll() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg.Engine.StopAll()
	l.state.Running = nil
	clear(l.startErrors)
	return l.saveLocked()
}

// Export returns the favourites in the shared file format.
func (l *Library) Export() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return ExportFavourites(l.state.Favourites)
}

// Import merges a favourites file into the list and returns its new length.
func (l *Library) Import(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	favs, err := ImportFavourites(l.state.Favourites, data)
	if err != nil {
		return 0, &InputError{err}
	}
	l.state.Favourites = favs
	return len(favs), l.saveLocked()
}
