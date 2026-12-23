package mobile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

func TestStopAfterTime(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	one, two := ta.add("One"), ta.add("Two")
	ta.must(ta.SetStop("time", 30))
	start := ta.clock.Unix()
	ta.must(ta.Start(one))
	if got := ta.stopsAt(one); got != start+30*60 {
		t.Fatalf("stopsAt = start + %d s", got-start)
	}
	ta.pass(10 * time.Minute)
	ta.must(ta.Start(two))
	ta.must(ta.Start(one)) // already runs: keeps its end
	ta.pass(20*time.Minute - time.Second)
	ta.wantRunning("one second early", one, two)
	ta.pass(time.Second)
	ta.wantRunning("at the end", two)
	ta.wantNote("One stopped because the time set in Settings was up.")
	ta.pass(10 * time.Minute)
	ta.wantRunning("at the second end")
	ta.wantNote("One and Two stopped because the time set in Settings was up.")
	if st, err := core.LoadState(filepath.Join(ta.dir, "state.json")); err != nil || len(st.Running) != 0 {
		t.Errorf("saved state = %+v, %v", st, err)
	}

	for what, again := range map[string]func() error{
		"off and on":     func() error { ta.must(ta.Stop(one)); return ta.Start(one) },
		"all off and on": func() error { ta.must(ta.StopAll()); return ta.StartAll() },
		"edit":           func() error { return ta.Edit(one, "New name", "example.invalid", 19133) },
		"SetStop":        func() error { return ta.SetStop("time", 30) },
	} {
		ta.must(ta.StopAll())
		ta.must(ta.Start(one))
		ta.wantNote("")
		ta.pass(29 * time.Minute)
		ta.must(again())
		if got := ta.stopsAt(one) - ta.clock.Unix(); got != 30*60 {
			t.Errorf("%s: %d s left, want 30 minutes", what, got)
		}
		ta.pass(2 * time.Minute)
		if ta.Running() == 0 {
			t.Errorf("%s: the old end hit the new world", what)
		}
	}
}

func TestStopAfterPlayerJoined(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	one, two := ta.add("One"), ta.add("Two")
	ta.must(ta.StartAll())
	ta.eng.transfer(one)
	ta.pass(5 * time.Second)
	ta.must(ta.SetStop("join", 120)) // the join before this doesn't count
	ta.pass(5 * time.Minute)
	ta.wantRunning("nobody joined", one, two)
	if got := ta.stopsAt(one); got != 0 {
		t.Errorf("stopsAt = %d before a join", got)
	}
	ta.eng.transfer(one)
	end := ta.clock.Unix() + 60
	if got := ta.stopsAt(one); got != end {
		t.Errorf("stopsAt = %d, want %d", got, end)
	}
	ta.pass(30 * time.Second)
	ta.eng.transfer(one)
	ta.pass(29 * time.Second)
	ta.wantRunning("59 s after the join", one, two)
	if got := ta.stopsAt(one); got != end {
		t.Errorf("the second join moved the end by %d s", got-end)
	}
	ta.pass(time.Second)
	ta.wantRunning("a minute after the join", two)
	ta.wantNote("One stopped because a player has joined.")
}

func TestNoteNamesWorldsWithTheirReason(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	one, two := ta.add("One"), ta.add("Two")
	ta.add("Three")
	ta.must(ta.StartAll())
	ta.pass(2 * time.Hour)
	ta.wantNote("One, Two and Three stopped because the time set in Settings was up.")

	ta.must(ta.Start(one))
	ta.pass(time.Hour)
	ta.must(ta.Start(two))
	ta.pass(time.Hour)
	ta.wantNote("One stopped because the time set in Settings was up.")
	ta.must(ta.SetStop("join", 120))
	ta.eng.transfer(two)
	ta.pass(2 * time.Minute)
	ta.wantNote("Two stopped because a player has joined.") // not One, it had another reason
}

func TestNeverStillNeedsNetwork(t *testing.T) {
	ta := newTestApp(t, t.TempDir())
	id := ta.add("Creative")
	ta.must(ta.SetStop("never", 120))
	ta.must(ta.Start(id))
	ta.eng.transfer(id)
	ta.pass(24 * time.Hour)
	ta.wantRunning("a day later", id)
	if got := ta.stopsAt(id); got != 0 {
		t.Errorf("stopsAt = %d", got)
	}
	ta.setIfaces(nil)
	ta.pass(time.Minute)
	ta.wantRunning("network gone")
	ta.wantNote(noteLeft)
}

func TestStopSettingIsKept(t *testing.T) {
	dir := t.TempDir()
	ta := newTestApp(t, dir)
	want := func(when, after string, minutes int) {
		t.Helper()
		if s := newTestApp(t, dir).view().Stop; s.After != after || s.Minutes != minutes {
			t.Errorf("%s: %+v, want %s, %d", when, s, after, minutes)
		}
	}
	want("missing file", "time", 120)
	ta.must(ta.SetStop("join", 15))
	want("saved", "join", 15)
	for _, bad := range []stopRule{{"sometimes", 60}, {"time", 0}, {"time", 1441}, {"never", 0}} {
		if ta.SetStop(bad.After, bad.Minutes) == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if s := ta.view().Stop; s != (stopRule{"join", 15}) {
		t.Errorf("a refused setting changed it to %+v", s)
	}
	want("after refused settings", "join", 15)
	for _, damaged := range []string{"garbage", `{"after":"sometimes","minutes":5}`, `{"after":"time","minutes":0}`} {
		ta.must(os.WriteFile(filepath.Join(dir, "settings.json"), []byte(damaged), 0o600))
		want(damaged, "time", 120)
	}
}
