package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// github answers like the real one: a forward to the page of the newest
// release. With an empty tag it answers with an error instead.
type github struct {
	*httptest.Server
	tag   atomic.Value
	asked atomic.Int32
}

func newGitHub(t *testing.T, tag string) *github {
	t.Helper()
	g := &github{}
	g.tag.Store(tag)
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.asked.Add(1)
		if r.Method != http.MethodHead || r.URL.Path != "/releases/latest" {
			t.Errorf("asked for %s %s", r.Method, r.URL.Path)
		}
		tag := g.tag.Load().(string)
		if tag == "" {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		w.Header().Set("Location", g.URL+"/releases/tag/"+tag)
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(g.Close)
	return g
}

// testUpdates is an Updates with a made up GitHub and clock.
type testUpdates struct {
	*Updates
	t     *testing.T
	mu    sync.Mutex
	clock time.Time
}

func newTestUpdates(t *testing.T, g *github, path, version string) *testUpdates {
	t.Helper()
	tu := &testUpdates{Updates: NewUpdates(path, version), t: t, clock: time.Unix(1_800_000_000, 0)}
	tu.url = g.URL + "/releases/latest"
	tu.now = func() time.Time { tu.mu.Lock(); defer tu.mu.Unlock(); return tu.clock }
	return tu
}

func (tu *testUpdates) pass(d time.Duration) {
	tu.mu.Lock()
	tu.clock = tu.clock.Add(d)
	tu.mu.Unlock()
}

// look opens the page: it asks if it is time, and returns what is shown once the answer is there.
func (tu *testUpdates) look() UpdateView {
	tu.t.Helper()
	tu.View()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		tu.Updates.mu.Lock()
		asking := tu.asking
		tu.Updates.mu.Unlock()
		if !asking {
			return tu.View()
		}
		if time.Now().After(end) {
			tu.t.Fatal("the question to GitHub never ended")
		}
	}
}

func (tu *testUpdates) want(when string, want UpdateView) {
	tu.t.Helper()
	if got := tu.look(); got != want {
		tu.t.Errorf("%s: %+v, want %+v", when, got, want)
	}
}

func (g *github) wantAsked(t *testing.T, when string, n int32) {
	t.Helper()
	if got := g.asked.Load(); got != n {
		t.Errorf("%s: GitHub was asked %d times, want %d", when, got, n)
	}
}

func TestUpdatesComparesReleases(t *testing.T) {
	for _, c := range []struct {
		own, tag, newer string
		latest          bool
	}{
		{"v1.0.3", "v1.0.4", "1.0.4", false},
		{"v1.0.9", "v1.0.10", "1.0.10", false}, // numbers, not text
		{"v1.9.9", "v2.0.0", "2.0.0", false},
		{"v1.0.4", "v1.0.4", "", true},
		{"v1.0.4", "v1.0.3", "", true}, // not published yet
		{"v1.0.3", "v1.0.4-beta", "", false},
		{"v1.0.3", "v1.0", "", false},
		{"v1.0.3", "1.0.4", "", false},
		{"v1.0.3", "v1.0.4%3Cb%3E", "", false},
		{"v1.0.3", "v9999999999.0.0", "", false},
	} {
		g := newGitHub(t, c.tag)
		tu := newTestUpdates(t, g, filepath.Join(t.TempDir(), "update.json"), c.own)
		tu.want(c.own+" and "+c.tag, UpdateView{Version: c.own[1:], Newer: c.newer, Latest: c.latest, Ask: true})
		g.wantAsked(t, c.tag, 1) // and it did not go where the answer points
	}
}

func TestUpdatesDoesNotWait(t *testing.T) {
	free := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-free }))
	defer slow.Close()
	defer close(free)
	u := NewUpdates(filepath.Join(t.TempDir(), "update.json"), "v1.0.3")
	u.url = slow.URL
	start := time.Now()
	if v := u.View(); v != (UpdateView{Version: "1.0.3", Ask: true}) {
		t.Errorf("view = %+v", v)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("View took %v", d)
	}
}

func TestUpdatesAsksOnceADay(t *testing.T) {
	g := newGitHub(t, "v1.0.3")
	path := filepath.Join(t.TempDir(), "update.json")
	tu := newTestUpdates(t, g, path, "v1.0.3")
	tu.look()
	tu.pass(24*time.Hour - time.Second)
	tu.look()
	g.wantAsked(t, "within a day", 1)

	again := newTestUpdates(t, g, path, "v1.0.3")
	again.want("after a restart", UpdateView{Version: "1.0.3", Latest: true, Ask: true})
	g.wantAsked(t, "after a restart", 1)

	g.tag.Store("v1.0.4")
	tu.pass(time.Second)
	tu.want("a day later", UpdateView{Version: "1.0.3", Newer: "1.0.4", Ask: true})
	g.wantAsked(t, "a day later", 2)
}

func TestUpdatesAfterFailure(t *testing.T) {
	g := newGitHub(t, "")
	tu := newTestUpdates(t, g, filepath.Join(t.TempDir(), "update.json"), "v1.0.3")
	unknown := UpdateView{Version: "1.0.3", Ask: true}
	tu.want("no answer", unknown)
	tu.pass(time.Hour - time.Second)
	tu.look()
	g.wantAsked(t, "within an hour", 1)
	g.tag.Store("v1.0.3")
	tu.pass(time.Second)
	tu.want("an hour later", UpdateView{Version: "1.0.3", Latest: true, Ask: true})
	g.wantAsked(t, "an hour later", 2)

	// An old "nothing newer" stops counting, an old "newer" stays true.
	g.tag.Store("")
	tu.pass(48 * time.Hour)
	tu.want("two days without an answer", unknown)
	g.tag.Store("v1.0.4")
	tu.pass(time.Hour)
	tu.look()
	g.tag.Store("")
	tu.pass(48 * time.Hour)
	tu.want("a known release", UpdateView{Version: "1.0.3", Newer: "1.0.4", Ask: true})
}

func TestUpdatesSwitch(t *testing.T) {
	g := newGitHub(t, "v1.0.4")
	path := filepath.Join(t.TempDir(), "update.json")
	tu := newTestUpdates(t, g, path, "v1.0.3")
	tu.look()
	if err := tu.SetAsk(false); err != nil {
		t.Fatal(err)
	}
	off := UpdateView{Version: "1.0.3"}
	tu.want("off", off)
	again := newTestUpdates(t, g, path, "v1.0.3")
	again.pass(48 * time.Hour)
	again.want("off after a restart", off)
	g.wantAsked(t, "off", 1)
	if err := again.SetAsk(true); err != nil {
		t.Fatal(err)
	}
	again.want("on again", UpdateView{Version: "1.0.3", Newer: "1.0.4", Ask: true})
	g.wantAsked(t, "on again", 2)
}

func TestUpdatesSwitchKeepsItsPlaceWhenNotSaved(t *testing.T) {
	u := NewUpdates(filepath.Join(t.TempDir(), "gone", "update.json"), "")
	if err := u.SetAsk(false); err == nil {
		t.Fatal("no error for a file that can't be written")
	}
	if !u.View().Ask {
		t.Error("shows off although that was not saved")
	}
}

func TestUpdatesNeedsReleaseNumber(t *testing.T) {
	g := newGitHub(t, "v1.0.4")
	for _, own := range []string{"", "(devel)", "v1.0.3+dirty", "v1.0.4-0.20261224151515-7b766d5aaaaa"} {
		tu := newTestUpdates(t, g, filepath.Join(t.TempDir(), "update.json"), own)
		tu.want(own, UpdateView{Ask: true})
	}
	g.wantAsked(t, "builds without a release number", 0)
}

func TestUpdatesWrongClock(t *testing.T) {
	g := newGitHub(t, "v1.0.4")
	path := filepath.Join(t.TempDir(), "update.json")
	early := newTestUpdates(t, g, path, "v1.0.3")
	early.pass(365 * 24 * time.Hour)
	early.look()
	newTestUpdates(t, g, path, "v1.0.3").look()
	g.wantAsked(t, "after a check dated a year ahead", 2)
}

func TestUpdatesDamagedFileMeansOff(t *testing.T) {
	g := newGitHub(t, "v1.0.4")
	path := filepath.Join(t.TempDir(), "update.json")
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	newTestUpdates(t, g, path, "v1.0.3").want("damaged file", UpdateView{Version: "1.0.3"})
	g.wantAsked(t, "damaged file", 0)
}
