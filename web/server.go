// Package web is the Debian service's web page: a home-network-only HTTPS
// JSON API with one admin password, plus the embedded static page.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gamingbalha/OpenBedrockConnect/core"
	"github.com/gamingbalha/OpenBedrockConnect/licences"
)

//go:embed static
var staticFiles embed.FS

const (
	cookieName  = "obc_session"
	sessionTTL  = 7 * 24 * time.Hour
	maxBody     = 64 << 10
	maxImport   = 1 << 20
	minPassword = 10
	csp         = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"
)

// Config wires a Server.
type Config struct {
	Engine       core.Engine
	StatePath    string
	KeyDir       string
	PasswordPath string
	State        core.State
	Updates      *core.Updates
	StartErrors  map[string]string // favourite ID → why it failed to start (from restore)
	Log          *slog.Logger
}

// Server serves the API and the page.
type Server struct {
	cfg  Config
	log  *slog.Logger
	sess *sessions
	lim  *limiter
	lib  *core.Library
}

func New(cfg Config) *Server {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Server{cfg: cfg, log: cfg.Log, sess: newSessions(sessionTTL), lim: newLimiter(5, time.Minute),
		lib: core.NewLibrary(core.LibraryConfig{Engine: cfg.Engine, StatePath: cfg.StatePath, KeyDir: cfg.KeyDir,
			State: cfg.State, StartErrors: cfg.StartErrors, Log: cfg.Log})}
}

// Handler returns the whole site, behind the home-network filter.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("POST /api/logout", s.auth(s.logout))
	mux.Handle("GET /api/state", s.auth(s.getState))
	mux.Handle("POST /api/favourites", s.auth(s.create))
	mux.Handle("PUT /api/favourites/{id}", s.auth(s.edit))
	mux.Handle("DELETE /api/favourites/{id}", s.auth(s.remove))
	mux.Handle("POST /api/favourites/{id}/start", s.auth(s.start))
	mux.Handle("POST /api/favourites/{id}/stop", s.auth(s.stop))
	mux.Handle("POST /api/start-all", s.auth(s.startAll))
	mux.Handle("POST /api/stop-all", s.auth(s.stopAll))
	mux.Handle("GET /api/export", s.auth(s.export))
	mux.Handle("POST /api/import", s.auth(s.importFavs))
	mux.Handle("POST /api/password", s.auth(s.changePassword))
	mux.Handle("PUT /api/update", s.auth(s.setUpdate))
	sub, _ := fs.Sub(staticFiles, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /licences.txt", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, licences.Text) })
	return lanOnly(securityHeaders(mux))
}

// lanOnly refuses anyone outside the home network, judged by the TCP peer
// only: forwarded headers are never trusted.
func lanOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !core.IsLocalSource(net.ParseIP(clientIP(r))) {
			http.Error(w, "Open Bedrock Connect is only available on the home network.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limitKey groups IPv6 addresses by /64, since one device can pick many addresses in it.
func limitKey(host string) string {
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return host
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type ctxSession struct{ token, csrf string }

// auth requires a session, and a matching CSRF token on state changes.
func (s *Server) auth(h func(http.ResponseWriter, *http.Request, ctxSession)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "please log in")
			return
		}
		hash, err := s.passwordHash()
		if err != nil {
			s.log.Error("cannot read the password file", "error", err)
		}
		csrf, ok := s.sess.get(c.Value, hash)
		if err != nil || !ok {
			writeErr(w, http.StatusUnauthorized, "please log in")
			return
		}
		if r.Method != http.MethodGet && !tokensEqual(r.Header.Get("X-CSRF-Token"), csrf) {
			writeErr(w, http.StatusForbidden, "missing or wrong CSRF token, reload the page")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxImport)
		h(w, r, ctxSession{token: c.Value, csrf: csrf})
	})
}

func tokensEqual(a, b string) bool { return a != "" && subtleEq(a, b) }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// readJSON decodes a small JSON body; on failure it answers the client itself.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return false
	}
	return true
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	// A page elsewhere can only send text/plain from the owner's browser without a preflight.
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "send JSON")
		return
	}
	if !s.lim.allow(limitKey(clientIP(r)), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	var req struct{ Password string }
	if !readJSON(w, r, &req) {
		return
	}
	hash, err := s.passwordHash()
	if err != nil {
		s.log.Error("cannot read the password file", "error", err)
		writeErr(w, http.StatusInternalServerError, "the password file cannot be read; run '/usr/local/bin/obc reset-password -data /var/lib/obc' as root")
		return
	}
	if !CheckPassword(req.Password, hash) {
		s.log.Warn("failed web login", "from", clientIP(r))
		writeErr(w, http.StatusUnauthorized, "wrong password")
		return
	}
	token, csrf := s.sess.create(hash)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionTTL / time.Second),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]string{"csrf": csrf})
}

func (s *Server) logout(w http.ResponseWriter, _ *http.Request, cs ctxSession) {
	s.sess.drop(cs.token)
	clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{})
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

// passwordHash reads the hash file on every use, so `obc reset-password`
// takes effect without restarting the service.
func (s *Server) passwordHash() (string, error) {
	b, err := os.ReadFile(s.cfg.PasswordPath)
	return strings.TrimSpace(string(b)), err
}

// answer sends v, or the library's error with the status code that fits it.
func answer(w http.ResponseWriter, code int, v any, err error) {
	var in *core.InputError
	switch {
	case err == nil:
		writeJSON(w, code, v)
	case errors.Is(err, core.ErrNoSuchServer):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.As(err, &in):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) getState(w http.ResponseWriter, _ *http.Request, cs ctxSession) {
	writeJSON(w, http.StatusOK, map[string]any{
		"supportedVersion": core.SupportedVersion, "csrf": cs.csrf, "favourites": s.lib.View(), "update": s.cfg.Updates.View(),
	})
}

func (s *Server) setUpdate(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	var in struct{ Ask bool }
	if !readJSON(w, r, &in) {
		return
	}
	answer(w, http.StatusOK, map[string]string{}, s.cfg.Updates.SetAsk(in.Ask))
}

type favInput struct {
	Name string
	Host string
	Port int
}

func (s *Server) create(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	var in favInput
	if !readJSON(w, r, &in) {
		return
	}
	f, err := s.lib.Create(in.Name, in.Host, in.Port)
	answer(w, http.StatusCreated, f, err)
}

func (s *Server) edit(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	var in favInput
	if !readJSON(w, r, &in) {
		return
	}
	f, err := s.lib.Edit(r.PathValue("id"), in.Name, in.Host, in.Port)
	answer(w, http.StatusOK, f, err)
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	answer(w, http.StatusOK, map[string]string{}, s.lib.Remove(r.PathValue("id")))
}

func (s *Server) start(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	answer(w, http.StatusOK, map[string]string{}, s.lib.Start(r.PathValue("id")))
}

func (s *Server) stop(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	answer(w, http.StatusOK, map[string]string{}, s.lib.Stop(r.PathValue("id")))
}

func (s *Server) startAll(w http.ResponseWriter, _ *http.Request, _ ctxSession) {
	answer(w, http.StatusOK, map[string]string{}, s.lib.StartAll())
}

func (s *Server) stopAll(w http.ResponseWriter, _ *http.Request, _ ctxSession) {
	answer(w, http.StatusOK, map[string]string{}, s.lib.StopAll())
}

func (s *Server) export(w http.ResponseWriter, _ *http.Request, _ ctxSession) {
	b, err := s.lib.Export()
	if err != nil {
		answer(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="open-bedrock-connect-favourites.json"`)
	w.Write(b)
}

func (s *Server) importFavs(w http.ResponseWriter, r *http.Request, _ ctxSession) {
	b, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErr(w, http.StatusRequestEntityTooLarge, "the file is larger than 1 MiB")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	n, err := s.lib.Import(b)
	answer(w, http.StatusOK, map[string]int{"count": n}, err)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, cs ctxSession) {
	if !s.lim.allow("change "+limitKey(clientIP(r)), time.Now()) { // counted apart from logins
		writeErr(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	var req struct{ Current, New string }
	if !readJSON(w, r, &req) {
		return
	}
	hash, err := s.passwordHash()
	if err != nil || !CheckPassword(req.Current, hash) {
		writeErr(w, http.StatusForbidden, "the current password is wrong")
		return
	}
	if len([]rune(req.New)) < minPassword {
		writeErr(w, http.StatusBadRequest, "the new password needs at least 10 characters")
		return
	}
	h, err := HashPassword(req.New)
	if err == nil {
		err = WritePasswordFile(s.cfg.PasswordPath, h, -1, -1)
	}
	if err != nil {
		s.log.Error("cannot save the new password", "error", err)
		writeErr(w, http.StatusInternalServerError, "could not save the new password")
		return
	}
	s.sess.dropAll() // this session too: log in again with the new password
	clearCookie(w)
	s.log.Info("web password changed", "from", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]string{})
}
