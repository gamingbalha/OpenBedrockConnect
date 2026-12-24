package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

const testPassword = "pw-correct-1"

// fakeEngine records what the server asks the engine to do.
type fakeEngine struct {
	mu        sync.Mutex
	running   map[string]core.Favourite
	calls     []string
	failStart map[string]error
}

func newFakeEngine() *fakeEngine {
	return &fakeEngine{running: map[string]core.Favourite{}, failStart: map[string]error{}}
}

func (e *fakeEngine) Start(f core.Favourite) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start "+f.ID)
	if err := e.failStart[f.ID]; err != nil {
		return err
	}
	if _, ok := e.running[f.ID]; ok {
		return errors.New("already running")
	}
	e.running[f.ID] = f
	return nil
}

func (e *fakeEngine) Stop(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stop "+id)
	if _, ok := e.running[id]; !ok {
		return errors.New("not running")
	}
	delete(e.running, id)
	return nil
}

func (e *fakeEngine) StopAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stopall")
	e.running = map[string]core.Favourite{}
}

func (e *fakeEngine) List() []core.EmulatorInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []core.EmulatorInfo
	for _, f := range e.running {
		out = append(out, core.EmulatorInfo{FavouriteID: f.ID, Name: f.Name})
	}
	return out
}

func (e *fakeEngine) callLog() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.calls...)
}

type testEnv struct {
	t      *testing.T
	srv    *Server
	h      http.Handler
	eng    *fakeEngine
	dir    string
	cookie *http.Cookie
	csrf   string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	hash, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	pwPath := filepath.Join(dir, "password")
	if err := WritePasswordFile(pwPath, hash, -1, -1); err != nil {
		t.Fatal(err)
	}
	upPath := filepath.Join(dir, "update.json") // checked just now, so no test asks GitHub
	if err := os.WriteFile(upPath, fmt.Appendf(nil, `{"checked":%d,"newest":"v1.0.4"}`, time.Now().Unix()), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := newFakeEngine()
	srv := New(Config{
		Engine: eng, StatePath: filepath.Join(dir, "state.json"), KeyDir: filepath.Join(dir, "keys"),
		PasswordPath: pwPath, State: core.State{Version: 1}, Updates: core.NewUpdates(upPath, "v1.0.3"),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return &testEnv{t: t, srv: srv, h: srv.Handler(), eng: eng, dir: dir}
}

// do sends a request from a home-network address unless remote is set.
func (e *testEnv) do(method, path, body string, opts ...func(*http.Request)) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest(method, "https://obc.local"+path, strings.NewReader(body))
	r.RemoteAddr = "192.168.1.20:5000"
	if body != "" {
		r.Header.Set("Content-Type", "application/json") // like app.js
	}
	if e.cookie != nil {
		r.AddCookie(e.cookie)
	}
	if e.csrf != "" {
		r.Header.Set("X-CSRF-Token", e.csrf)
	}
	for _, o := range opts {
		o(r)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *testEnv) login() {
	e.t.Helper()
	w := e.do("POST", "/api/login", `{"password":"`+testPassword+`"}`)
	if w.Code != 200 {
		e.t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == "obc_session" {
			e.cookie = c
		}
	}
	var resp struct{ CSRF string }
	json.Unmarshal(w.Body.Bytes(), &resp)
	e.csrf = resp.CSRF
}

func (e *testEnv) createFav(name, host string) string {
	e.t.Helper()
	w := e.do("POST", "/api/favourites", `{"name":"`+name+`","host":"`+host+`","port":19132}`)
	if w.Code != 201 {
		e.t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var f core.Favourite
	json.Unmarshal(w.Body.Bytes(), &f)
	return f.ID
}

type stateResp struct {
	SupportedVersion string
	CSRF             string
	Favourites       []struct {
		ID, Name, Host string
		Port           int
		Running        bool
		StartError     string
		Info           *core.EmulatorInfo
	}
}

func (e *testEnv) state() stateResp {
	e.t.Helper()
	w := e.do("GET", "/api/state", "")
	if w.Code != 200 {
		e.t.Fatalf("state: %d %s", w.Code, w.Body)
	}
	var s stateResp
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func from(addr string) func(*http.Request) { return func(r *http.Request) { r.RemoteAddr = addr } }

func TestLANOnlyIgnoresForwardedHeaders(t *testing.T) {
	e := newTestEnv(t)
	spoof := func(r *http.Request) {
		r.RemoteAddr = "203.0.113.9:4000"
		r.Header.Set("X-Forwarded-For", "192.168.1.5")
		r.Header.Set("X-Real-IP", "192.168.1.5")
	}
	for _, p := range []string{"/", "/api/login"} {
		method := "GET"
		if p == "/api/login" {
			method = "POST"
		}
		if w := e.do(method, p, `{"password":"`+testPassword+`"}`, spoof); w.Code != 403 {
			t.Errorf("%s from outside: %d, want 403", p, w.Code)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := newTestEnv(t)
	w := e.do("GET", "/", "")
	want := "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"
	if got := w.Header().Get("Content-Security-Policy"); got != want {
		t.Errorf("CSP %q", got)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers %v", w.Header())
	}
	if w := e.do("GET", "/api/state", ""); w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("api cache-control %q", w.Header().Get("Cache-Control"))
	}
}

func TestLoginFlow(t *testing.T) {
	e := newTestEnv(t)
	if w := e.do("POST", "/api/login", `{"password":"nope"}`); w.Code != 401 {
		t.Fatalf("wrong password: %d", w.Code)
	}
	e.login()
	c := e.cookie
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 604800 || c.Path != "/" {
		t.Fatalf("cookie %+v", c)
	}
	if e.csrf == "" {
		t.Fatal("no csrf token")
	}
	if s := e.state(); s.SupportedVersion != core.SupportedVersion || s.CSRF != e.csrf {
		t.Fatalf("state %+v", s)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newTestEnv(t)
	for i := 0; i < 5; i++ {
		if w := e.do("POST", "/api/login", `{"password":"nope"}`); w.Code != 401 {
			t.Fatalf("attempt %d: %d", i+1, w.Code)
		}
	}
	if w := e.do("POST", "/api/login", `{"password":"`+testPassword+`"}`); w.Code != 429 {
		t.Fatalf("6th attempt: %d, want 429", w.Code)
	}
}

func TestAPIRequiresSession(t *testing.T) {
	e := newTestEnv(t)
	if w := e.do("GET", "/api/state", ""); w.Code != 401 {
		t.Fatalf("no session: %d", w.Code)
	}
}

func TestCSRFRequired(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	good := e.csrf
	e.csrf = ""
	if w := e.do("POST", "/api/favourites", `{"name":"A","host":"a.example.com","port":19132}`); w.Code != 403 {
		t.Fatalf("no token: %d", w.Code)
	}
	e.csrf = "wrong"
	if w := e.do("POST", "/api/favourites", `{"name":"A","host":"a.example.com","port":19132}`); w.Code != 403 {
		t.Fatalf("wrong token: %d", w.Code)
	}
	e.csrf = good
	e.createFav("A", "a.example.com")
}

func savedState(t *testing.T, dir string) core.State {
	t.Helper()
	s, err := core.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFavouriteLifecycle(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	id := e.createFav("A", "a.example.com")
	if w := e.do("POST", "/api/favourites/"+id+"/start", ""); w.Code != 200 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if s := savedState(t, e.dir); len(s.Running) != 1 || s.Running[0] != id {
		t.Fatalf("running not saved: %+v", s)
	}
	if s := e.state(); !s.Favourites[0].Running || s.Favourites[0].Info == nil {
		t.Fatalf("state %+v", s)
	}

	if w := e.do("PUT", "/api/favourites/"+id, `{"name":"A2","host":"b.example.com","port":19133}`); w.Code != 200 {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	calls := e.eng.callLog()
	if got := strings.Join(calls[len(calls)-2:], ","); got != "stop "+id+",start "+id {
		t.Fatalf("edit while running called %v", calls)
	}
	if f := savedState(t, e.dir).Favourites[0]; f.Name != "A2" || f.Host != "b.example.com" || f.Port != 19133 || f.ID != id {
		t.Fatalf("edit not saved: %+v", f)
	}

	keyPath := core.KeyPath(filepath.Join(e.dir, "keys"), id)
	os.MkdirAll(filepath.Dir(keyPath), 0o700)
	os.WriteFile(keyPath, []byte("key"), 0o600)
	if w := e.do("DELETE", "/api/favourites/"+id, ""); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("key file not removed")
	}
	if s := savedState(t, e.dir); len(s.Favourites) != 0 || len(s.Running) != 0 {
		t.Fatalf("delete not saved: %+v", s)
	}
	if len(e.eng.List()) != 0 {
		t.Fatal("still running after delete")
	}
}

func TestStartErrorShown(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	id := e.createFav("A", "a.example.com")
	e.eng.failStart[id] = errors.New("UDP port 7551 is already in use")
	if w := e.do("POST", "/api/favourites/"+id+"/start", ""); w.Code != 500 || !strings.Contains(w.Body.String(), "already in use") {
		t.Fatalf("failed start: %d %s", w.Code, w.Body)
	}
	if s := e.state(); s.Favourites[0].StartError == "" {
		t.Fatal("start error not shown")
	}
	delete(e.eng.failStart, id)
	e.do("POST", "/api/favourites/"+id+"/start", "")
	if s := e.state(); s.Favourites[0].StartError != "" || !s.Favourites[0].Running {
		t.Fatalf("after a good start: %+v", s.Favourites[0])
	}
}

func TestStartAllStopAll(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	e.createFav("A", "a.example.com")
	e.createFav("B", "b.example.com")
	if w := e.do("POST", "/api/start-all", ""); w.Code != 200 {
		t.Fatalf("start-all: %d %s", w.Code, w.Body)
	}
	if len(e.eng.List()) != 2 || len(savedState(t, e.dir).Running) != 2 {
		t.Fatal("not all started")
	}
	if w := e.do("POST", "/api/stop-all", ""); w.Code != 200 {
		t.Fatalf("stop-all: %d", w.Code)
	}
	if len(e.eng.List()) != 0 || len(savedState(t, e.dir).Running) != 0 {
		t.Fatal("not all stopped")
	}
}

func TestExportHasNoKeys(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	e.createFav("A", "a.example.com")
	w := e.do("GET", "/api/export", "")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "open-bedrock-connect-favourites.json") {
		t.Fatalf("export: %d %v", w.Code, w.Header())
	}
	var f core.FavouritesFile
	if err := json.Unmarshal(w.Body.Bytes(), &f); err != nil || len(f.Favourites) != 1 {
		t.Fatalf("export body %s", w.Body)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), "key") {
		t.Fatal("export mentions keys")
	}
}

func TestImport(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	body := `{"version":1,"favourites":[{"id":"x y","name":"Imp","host":"i.example.com","port":19132,"guid":0}]}`
	if w := e.do("POST", "/api/import", body); w.Code != 200 {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	if s := savedState(t, e.dir); len(s.Favourites) != 1 || s.Favourites[0].Name != "Imp" {
		t.Fatalf("not imported: %+v", s)
	}
}

func TestImportTooLarge(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	if w := e.do("POST", "/api/import", strings.Repeat("x", 2<<20)); w.Code != 413 {
		t.Fatalf("2 MiB import: %d", w.Code)
	}
}

func TestChangePassword(t *testing.T) {
	e := newTestEnv(t)
	other := newTestEnvSharing(e)
	other.login()
	e.login()
	if w := e.do("POST", "/api/password", `{"current":"nope","new":"new-password-2"}`); w.Code != 403 {
		t.Fatalf("wrong current: %d", w.Code)
	}
	if w := e.do("POST", "/api/password", `{"current":"`+testPassword+`","new":"short"}`); w.Code != 400 {
		t.Fatalf("too short: %d", w.Code)
	}
	w := e.do("POST", "/api/password", `{"current":"`+testPassword+`","new":"new-password-2"}`)
	if w.Code != 200 {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Name != cookieName || c[0].MaxAge >= 0 {
		t.Fatalf("session cookie not cleared: %v", c)
	}
	// Every session ends, the one that changed it too (owner's wish).
	for name, env := range map[string]*testEnv{"other": other, "own": e} {
		if w := env.do("GET", "/api/state", ""); w.Code != 401 {
			t.Fatalf("%s session still valid: %d", name, w.Code)
		}
	}
	fresh := newTestEnvSharing(e)
	if w := fresh.do("POST", "/api/login", `{"password":"`+testPassword+`"}`); w.Code != 401 {
		t.Fatalf("old password still works: %d", w.Code)
	}
	if w := fresh.do("POST", "/api/login", `{"password":"new-password-2"}`); w.Code != 200 {
		t.Fatalf("new password: %d", w.Code)
	}
}

// Whoever finds an open session must not be able to guess the password.
func TestChangePasswordRateLimit(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	for i := 0; i < 5; i++ {
		if w := e.do("POST", "/api/password", `{"current":"nope","new":"new-password-2"}`); w.Code != 403 {
			t.Fatalf("attempt %d: %d", i+1, w.Code)
		}
	}
	if w := e.do("POST", "/api/password", `{"current":"`+testPassword+`","new":"new-password-2"}`); w.Code != 429 {
		t.Fatalf("6th attempt: %d, want 429", w.Code)
	}
}

// newTestEnvSharing is a second browser talking to the same server.
func newTestEnvSharing(e *testEnv) *testEnv {
	return &testEnv{t: e.t, srv: e.srv, h: e.h, eng: e.eng, dir: e.dir}
}

// A page on the internet can send a "simple" text/plain POST from the owner's
// browser; login must refuse it so such a page can't burn the attempts.
func TestLoginNeedsJSON(t *testing.T) {
	e := newTestEnv(t)
	plain := func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
	if w := e.do("POST", "/api/login", `{"password":"`+testPassword+`"}`, plain); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain login: %d", w.Code)
	}
}

func TestLoginRateLimitIPv6Prefix(t *testing.T) {
	e := newTestEnv(t)
	for i := 0; i < 6; i++ {
		addr := func(r *http.Request) { r.RemoteAddr = fmt.Sprintf("[fd00:1:2:3::%x]:5000", i+1) }
		w := e.do("POST", "/api/login", `{"password":"nope"}`, addr)
		if i < 5 && w.Code != 401 || i == 5 && w.Code != 429 {
			t.Fatalf("attempt %d from a new address in the same /64: %d", i+1, w.Code)
		}
	}
}

// Link-local clients carry a zone ("%eth0") that net.ParseIP rejects, so they
// never reach login: rotating link-local addresses can't dodge the limit.
func TestZonedLinkLocalRefused(t *testing.T) {
	e := newTestEnv(t)
	zoned := func(r *http.Request) { r.RemoteAddr = "[fe80::1%eth0]:5000" }
	if w := e.do("POST", "/api/login", `{"password":"nope"}`, zoned); w.Code != http.StatusForbidden {
		t.Fatalf("zoned link-local: %d", w.Code)
	}
}

// obc reset-password runs as a separate program and only rewrites the file;
// sessions logged in with the old password must end anyway.
func TestPasswordResetFromShellEndsSessions(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	e.state()
	h, err := HashPassword("reset-password-3")
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePasswordFile(e.srv.cfg.PasswordPath, h, -1, -1); err != nil {
		t.Fatal(err)
	}
	if w := e.do("GET", "/api/state", ""); w.Code != 401 {
		t.Fatalf("session survived the reset: %d", w.Code)
	}
}

func TestUpdateNoticeAndItsSwitch(t *testing.T) {
	e := newTestEnv(t)
	if w := e.do("PUT", "/api/update", `{"ask":false}`); w.Code != 401 {
		t.Fatalf("switched without a login: %d", w.Code)
	}
	e.login()
	want := func(newer string, ask bool) {
		t.Helper()
		var s struct{ Update core.UpdateView }
		if err := json.Unmarshal(e.do("GET", "/api/state", "").Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if s.Update != (core.UpdateView{Version: "1.0.3", Newer: newer, Ask: ask}) {
			t.Errorf("update = %+v, want newer %q, ask %v", s.Update, newer, ask)
		}
	}
	want("1.0.4", true)
	for _, on := range []bool{false, true} {
		if w := e.do("PUT", "/api/update", fmt.Sprintf(`{"ask":%v}`, on)); w.Code != 200 {
			t.Fatalf("switch to %v: %d %s", on, w.Code, w.Body)
		}
		want(map[bool]string{true: "1.0.4"}[on], on)
	}
}
