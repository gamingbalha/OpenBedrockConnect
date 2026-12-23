package core

import (
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// joinHandler answers like a NetherNet server: only /v1/join exists.
func joinHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/join", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"name":"Real","protocol":2259,"version":"1.26.70","players":3,"maxPlayers":20}`))
	})
	return mux
}

func tlsServer(t *testing.T, h http.Handler, trusted bool) *httptest.Server {
	t.Helper()
	s := httptest.NewUnstartedServer(h)
	s.Config.ErrorLog = log.New(io.Discard, "", 0) // refused handshakes are expected
	s.StartTLS()
	t.Cleanup(s.Close)
	old := consoleRoots
	consoleRoots = x509.NewCertPool()
	if trusted {
		consoleRoots.AddCert(s.Certificate())
	}
	t.Cleanup(func() { consoleRoots = old })
	return s
}

// wantStatus checks for the status joinHandler sends.
func wantStatus(t *testing.T, st *Status) {
	t.Helper()
	if st == nil {
		t.Fatal("no status")
	}
	if st.Players != 3 || st.MaxPlayers != 20 || st.Version != "1.26.70" {
		t.Fatalf("status %+v", *st)
	}
}

func wantProblem(t *testing.T, address string, parts ...string) *Status {
	t.Helper()
	got, st := CheckConsoles(ctxFor(t, 5*time.Second), address)
	if got == "" {
		t.Fatalf("%s: reported as fine for consoles", address)
	}
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Fatalf("%s: %q does not mention %q", address, got, p)
		}
	}
	return st
}

func TestCheckConsolesTrustedCertificate(t *testing.T) {
	s := tlsServer(t, joinHandler(), true)
	p, st := CheckConsoles(ctxFor(t, 5*time.Second), s.Listener.Addr().String())
	if p != "" {
		t.Fatalf("problem %q", p)
	}
	wantStatus(t, st)
}

// The CubeCraft case: a real certificate, but for another name.
func TestCheckConsolesCertificateForOtherName(t *testing.T) {
	s := tlsServer(t, joinHandler(), true)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	wantStatus(t, wantProblem(t, "localhost:"+port, "example.com", "localhost"))
}

func TestCheckConsolesUntrustedCertificate(t *testing.T) {
	s := tlsServer(t, joinHandler(), false)
	wantStatus(t, wantProblem(t, s.Listener.Addr().String(), "not trusted"))
}

// The Geyser default: NetherNet over plain HTTP.
func TestCheckConsolesPlainHTTP(t *testing.T) {
	s := httptest.NewServer(joinHandler())
	t.Cleanup(s.Close)
	wantStatus(t, wantProblem(t, s.Listener.Addr().String(), "no HTTPS"))
}

// Whatever a server sends back, only a small and valid answer counts as a status.
func TestCheckConsolesIgnoresBadStatus(t *testing.T) {
	for name, body := range map[string]string{
		"empty":     "",
		"website":   "<html>hello</html>",
		"too large": `{"players":3,"version":"` + strings.Repeat("x", 1<<20) + `"}`,
		"overflow":  `{"players":99999999999}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }), true)
			if _, st := CheckConsoles(ctxFor(t, 5*time.Second), s.Listener.Addr().String()); st != nil {
				t.Fatalf("status with %d players", st.Players)
			}
		})
	}
}

func TestCheckConsolesNoNetherNet(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().String()
	l.Close()
	if st := wantProblem(t, closed, "NetherNet"); st != nil {
		t.Fatalf("status %+v from a closed port", *st)
	}

	website := tlsServer(t, http.NotFoundHandler(), true)
	wantProblem(t, website.Listener.Addr().String(), "NetherNet")
}

// A server must not be able to point the check at another address.
func TestCheckConsolesDoesNotFollowRedirects(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	t.Cleanup(other.Close)
	s := tlsServer(t, http.RedirectHandler(other.URL, http.StatusFound), true)
	wantProblem(t, s.Listener.Addr().String(), "NetherNet")
	if hit {
		t.Fatal("followed the redirect")
	}
}

func TestManagerReportsConsoleProblem(t *testing.T) {
	s := httptest.NewServer(joinHandler())
	t.Cleanup(s.Close)
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "Plain", "127.0.0.1", s.Listener.Addr().(*net.TCPAddr).Port)
	if err := m.Start(f); err != nil {
		t.Fatal(err)
	}
	if !waitFor(t, 5*time.Second, func() bool { i, _ := infoFor(m, f.ID); return i.ConsoleChecked }) {
		t.Fatal("console check never finished")
	}
	if i, _ := infoFor(m, f.ID); !strings.Contains(i.ConsoleProblem, "no HTTPS") {
		t.Fatalf("problem %q", i.ConsoleProblem)
	}
}

// Some servers don't answer the RakNet ping, but do answer on /v1/join.
func TestManagerStatusWithoutRakNet(t *testing.T) {
	old := consoleInterval
	consoleInterval = 100 * time.Millisecond
	t.Cleanup(func() { consoleInterval = old })

	s := httptest.NewServer(joinHandler())
	t.Cleanup(s.Close)
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "NetherNet only", "127.0.0.1", s.Listener.Addr().(*net.TCPAddr).Port)
	if err := m.Start(f); err != nil {
		t.Fatal(err)
	}
	if !waitFor(t, 5*time.Second, func() bool { i, _ := infoFor(m, f.ID); return i.Online }) {
		t.Fatal("never online")
	}
	if i, _ := infoFor(m, f.ID); i.Players != 3 || i.MaxPlayers != 20 || i.ServerVersion != "1.26.70" || i.LastError != "" {
		t.Fatalf("info %+v", i)
	}

	s.Close() // an old answer must not keep a dead server online
	if !waitFor(t, 10*time.Second, func() bool { i, _ := infoFor(m, f.ID); return !i.Online && i.LastError != "" }) {
		t.Fatal("still online after the server stopped")
	}
}
