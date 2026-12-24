package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	latestRelease = "https://github.com/gamingbalha/OpenBedrockConnect/releases/latest"
	askEvery      = 24 * time.Hour
	askAgain      = time.Hour // after a failure
)

// Updates knows whether a newer release of Open Bedrock Connect is out. It asks
// GitHub in the background when View is called, so only while someone looks.
type Updates struct {
	path    string // keeps the last answer and the switch
	version string // this program's own release tag, "" if it was built without one
	url     string
	now     func() time.Time

	mu     sync.Mutex
	saved  updateFile
	asking bool
	failed int64 // when GitHub last gave no usable answer
}

// Times are Unix seconds: Go's other clock stands still while a phone sleeps deeply.
type updateFile struct {
	Off     bool   `json:"off"`
	Checked int64  `json:"checked"`
	Newest  string `json:"newest"`
}

// UpdateView is what the web page and the app show.
type UpdateView struct {
	Version string `json:"version"` // of this program, "" if it was built without a release number
	Newer   string `json:"newer"`   // a newer release that is out, or ""
	Latest  bool   `json:"latest"`  // GitHub said lately that there is nothing newer
	Ask     bool   `json:"ask"`     // the owner's switch
}

// NewUpdates reads what was saved at path. version is this program's own release
// tag, like v1.0.4. A program without one never asks.
func NewUpdates(path, version string) *Updates {
	u := &Updates{path: path, url: latestRelease, now: time.Now}
	if numbers(version) != nil {
		u.version = version
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return u
	}
	if err != nil || json.Unmarshal(b, &u.saved) != nil {
		u.saved = updateFile{Off: true} // the owner may have switched it off
	}
	return u
}

// View returns what is known now. If it is time to ask GitHub, that happens in
// the background and the answer is there the next time.
func (u *Updates) View() UpdateView {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := UpdateView{Ask: !u.saved.Off}
	if u.version == "" {
		return v
	}
	v.Version = u.version[1:]
	if u.saved.Off {
		return v
	}
	now := u.now().Unix()
	if !u.asking && !within(now, u.saved.Checked, askEvery) && !within(now, u.failed, askAgain) {
		u.asking = true
		go u.ask()
	}
	if slices.Compare(numbers(u.saved.Newest), numbers(u.version)) > 0 {
		v.Newer = u.saved.Newest[1:]
	} else {
		v.Latest = within(now, u.saved.Checked, 2*askEvery)
	}
	return v
}

// SetAsk turns the questions to GitHub, and with them the notices, on or off.
func (u *Updates) SetAsk(on bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	old := u.saved
	u.saved.Off = !on
	err := u.save()
	if err != nil {
		u.saved = old
	}
	return err
}

func (u *Updates) ask() {
	tag, err := latestTag(u.url)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.asking = false
	if err == nil {
		u.saved.Newest, u.saved.Checked = tag, u.now().Unix()
		err = u.save()
	} else {
		u.failed = u.now().Unix()
	}
	if err != nil {
		slog.Warn("could not check for a newer version", "error", err)
	}
}

func (u *Updates) save() error {
	b, err := json.Marshal(u.saved)
	if err != nil {
		return err
	}
	return WriteFileAtomic(u.path, b)
}

// within tells whether at was less than d ago. A time in the future comes from a wrong clock.
func within(now, at int64, d time.Duration) bool {
	return at <= now && now-at < int64(d/time.Second)
}

// latestTag asks GitHub for the tag of the newest release: it forwards to the
// page of that release, and the address of that page ends with the tag.
func latestTag(url string) (string, error) {
	c := http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := c.Head(url)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	tag := path.Base(res.Header.Get("Location"))
	if numbers(tag) == nil {
		return "", fmt.Errorf("unexpected answer from %s: %s", url, res.Status)
	}
	return tag, nil
}

var releaseTag = regexp.MustCompile(`^v(\d{1,9})\.(\d{1,9})\.(\d{1,9})$`)

// numbers splits a release tag like v1.0.4, nil if it is anything else.
func numbers(tag string) []int {
	m := releaseTag.FindStringSubmatch(tag)
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}
