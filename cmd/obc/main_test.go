package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gamingbalha/OpenBedrockConnect/core"
	"github.com/gamingbalha/OpenBedrockConnect/web"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestEnsureCertStable(t *testing.T) {
	dir := t.TempDir()
	c1, err := ensureCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := ensureCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c1.Leaf == nil || c2.Leaf == nil || c1.Leaf.SerialNumber.Cmp(c2.Leaf.SerialNumber) != 0 {
		t.Fatal("second call did not load the same certificate")
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(filepath.Join(dir, "key.pem")); fi.Mode().Perm() != 0o600 {
			t.Fatalf("key mode %v", fi.Mode().Perm())
		}
	}
}

type fakeEngine struct {
	started []string
	fail    map[string]bool
}

func (e *fakeEngine) Start(f core.Favourite) error {
	if e.fail[f.ID] {
		return errors.New("UDP port 7551 is already in use")
	}
	e.started = append(e.started, f.ID)
	return nil
}
func (e *fakeEngine) Stop(string) error         { return nil }
func (e *fakeEngine) StopAll()                  {}
func (e *fakeEngine) List() []core.EmulatorInfo { return nil }

func TestRestoreKeepsStartErrors(t *testing.T) {
	a, _ := core.NewFavourite("A", "a.example.com", 19132)
	b, _ := core.NewFavourite("B", "b.example.com", 19132)
	eng := &fakeEngine{fail: map[string]bool{b.ID: true}}
	st := core.State{Version: 1, Favourites: []core.Favourite{a, b}, Running: []string{a.ID, b.ID, "gone"}}
	errs := restore(eng, st, quiet)
	if len(eng.started) != 1 || eng.started[0] != a.ID {
		t.Fatalf("started %v", eng.started)
	}
	if len(errs) != 1 || !strings.Contains(errs[b.ID], "already in use") {
		t.Fatalf("errors %v", errs)
	}
}

func TestServeKeepsRunningWhenPortBusy(t *testing.T) {
	dir := t.TempDir()
	busy, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	f, _ := core.NewFavourite("A", "a.example.com", 19132)
	if err := core.SaveState(filepath.Join(dir, "state.json"), core.State{Version: 1, Favourites: []core.Favourite{f}, Running: []string{f.ID}}); err != nil {
		t.Fatal(err)
	}
	h, _ := web.HashPassword("test-password-1")
	web.WritePasswordFile(filepath.Join(dir, "password"), h, -1, -1)

	hs, m, err := setup(dir, "127.0.0.1:0", busy.LocalAddr().String(), quiet)
	if err != nil {
		t.Fatalf("setup failed with a busy LAN port: %v", err)
	}
	defer m.StopAll()

	req := func(method, path, body string, c *http.Cookie, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://obc.local"+path, strings.NewReader(body))
		r.RemoteAddr = "192.168.1.20:5000"
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		hs.Handler.ServeHTTP(w, r)
		return w
	}
	w := req("POST", "/api/login", `{"password":"test-password-1"}`, nil, "")
	if w.Code != 200 {
		t.Fatalf("login %d", w.Code)
	}
	cookie := w.Result().Cookies()[0]
	w = req("GET", "/api/state", "", cookie, "")
	var s struct {
		Favourites []struct{ StartError string }
	}
	json.Unmarshal(w.Body.Bytes(), &s)
	if len(s.Favourites) != 1 || !strings.Contains(s.Favourites[0].StartError, "in use") {
		t.Fatalf("state %s", w.Body)
	}
}

func TestSetupNeedsPassword(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	_, m, err := setup(dir, "127.0.0.1:0", "127.0.0.1:0", quiet)
	if err == nil {
		m.StopAll()
		t.Fatal("started without a password")
	}
	if want := "obc reset-password -data " + dir; !strings.Contains(err.Error(), want) {
		t.Fatalf("%q does not name the way out: %s", err, want)
	}
	if err := run([]string{"reset-password", "-data", dir}, quiet); err != nil {
		t.Fatalf("the advice does not work: %v", err)
	}
	if _, m, err = setup(dir, "127.0.0.1:0", "127.0.0.1:0", quiet); err != nil {
		t.Fatal(err)
	}
	m.StopAll()
}

func TestSetupRefusesCorruptState(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("garbage"), 0o600)
	if _, _, err := setup(dir, "127.0.0.1:0", "127.0.0.1:0", quiet); err == nil {
		t.Fatal("corrupt state accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "state.json")); string(b) != "garbage" {
		t.Fatal("corrupt state overwritten")
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	for _, args := range [][]string{{"reset-pasword"}, {"serve", "extra"}, {"reset-password", "-data", t.TempDir(), "extra"}} {
		if err := run(args, quiet); err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}
