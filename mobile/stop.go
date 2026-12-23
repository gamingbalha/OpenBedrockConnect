package mobile

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

const (
	noteTime   = " stopped because the time set in Settings was up." // after the worlds' names
	noteJoined = " stopped because a player has joined."

	maxStopMinutes = 24 * 60
	graceSeconds   = 60 // after a join and after the network is gone
)

var checkInterval = 5 * time.Second

// stopRule is the owner's setting for when worlds stop by themselves.
type stopRule struct {
	After   string `json:"after"` // "time", "join" or "never"
	Minutes int    `json:"minutes"`
}

func (r stopRule) valid() bool {
	return slices.Contains([]string{"time", "join", "never"}, r.After) && r.Minutes >= 1 && r.Minutes <= maxStopMinutes
}

func loadStopRule(path string) stopRule {
	var r stopRule
	if b, err := os.ReadFile(path); err != nil || json.Unmarshal(b, &r) != nil || !r.valid() {
		return stopRule{After: "time", Minutes: 120}
	}
	return r
}

// SetStop changes when worlds stop by themselves: after "time", "join" or
// "never". For running worlds it counts from now.
func (a *App) SetStop(after string, minutes int) error {
	r := stopRule{after, minutes}
	if !r.valid() {
		return errors.New("this setting is not valid")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := core.WriteFileAtomic(a.settingsPath, b); err != nil {
		slog.Error("cannot save the settings", "error", err)
		return errors.New("could not save")
	}
	a.stop = r
	a.stopped = nil // from now on worlds may stop for another reason
	for _, i := range a.eng.List() {
		if w := a.runs[i.FavouriteID]; w != nil {
			*w = run{since: a.unix(), ignore: i.Transfers}
		}
	}
	return nil
}

// run is what is known about the end of a running world. Times are Unix seconds.
type run struct {
	since  int64
	ignore int   // joins that don't count, because they were before the setting changed
	joined int64 // the first join that counts, 0 while there is none
}

// end is when the world is due, 0 while there is no end.
func (w *run) end(r stopRule) int64 {
	switch {
	case r.After == "time":
		return w.since + int64(r.Minutes)*60
	case r.After == "join" && w.joined != 0:
		return w.joined + graceSeconds
	}
	return 0
}

// noteJoins remembers when the first player joined each world. a.mu must be held.
func (a *App) noteJoins() {
	for _, i := range a.eng.List() {
		if w := a.runs[i.FavouriteID]; w != nil && w.joined == 0 && i.Transfers > w.ignore {
			w.joined = a.unix()
		}
	}
}

// watch checks the worlds until none runs any more.
func (a *App) watch() {
	for {
		time.Sleep(a.interval)
		a.check()
		a.mu.Lock()
		if len(a.runs) == 0 {
			a.watching = false
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
	}
}

// check stops all worlds when the network is gone, and the worlds that are due.
func (a *App) check() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.runs) == 0 {
		return
	}
	now := a.unix()
	if a.stillThere() || now < a.seen { // the second case: the phone's clock was set back
		a.seen = now
	}
	if now-a.seen >= graceSeconds {
		a.lib.StopAll() // a failed save is logged, and the list of running worlds is not used on the phone
		a.note = noteLeft
		return
	}
	a.noteJoins()
	for _, f := range a.lib.View() {
		w := a.runs[f.ID]
		if w == nil {
			continue
		}
		if end := w.end(a.stop); end != 0 && now >= end {
			a.lib.Stop(f.ID)
			a.stopped = append(a.stopped, f.Name)
			why := noteTime
			if a.stop.After == "join" {
				why = noteJoined
			}
			a.note = listNames(a.stopped) + why
		}
	}
}

// listNames writes "A", "A and B" or "A, B and C".
func listNames(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}
