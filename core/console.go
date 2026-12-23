package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	// A minimal container may have no root certificates, and then every server
	// would look untrusted. Go only uses these when the system has none.
	_ "golang.org/x/crypto/x509roots/fallback"
)

// How often and how long to check; variables so tests can shorten them.
var (
	consoleInterval = time.Minute
	consoleTimeout  = 5 * time.Second
)

// consoleRoots overrides the trusted certificate authorities in tests.
var consoleRoots *x509.CertPool

// CheckConsoles reports why consoles can't join the server at address
// ("host:port") once they are sent there, or "" if nothing is in the way. It
// also returns the status the server gave along with that answer, or nil.
//
// Since Minecraft 1.26.70 a console first asks https://address/v1/join and
// gives up unless the certificate is trusted and made out to that host. The PC
// is not that strict, so without this check a server looks fine but fails on
// consoles with "Door".
func CheckConsoles(ctx context.Context, address string) (string, *Status) {
	const noAnswer = "It gives no NetherNet answer. It is offline, or it only offers the older way to connect."
	ctx, cancel := context.WithTimeout(ctx, consoleTimeout)
	defer cancel()

	code, st, err := getJoin(ctx, "https://"+address, &tls.Config{RootCAs: consoleRoots})
	var badCert *tls.CertificateVerificationError
	switch {
	case err == nil && code == http.StatusOK:
		return "", st
	case err == nil:
		return noAnswer, nil
	case errors.As(err, &badCert):
		// Only the displayed player count and version come from this answer, and
		// the ordinary status ping is not protected either.
		_, st, _ = getJoin(ctx, "https://"+address, &tls.Config{InsecureSkipVerify: true})
		return certProblem(err, address), st
	}
	if code, st, err := getJoin(ctx, "http://"+address, nil); err == nil && code == http.StatusOK {
		return "It has no HTTPS. The server needs a certificate for its host name.", st
	}
	return noAnswer, nil
}

// certProblem explains why a console refuses the certificate of address.
func certProblem(err error, address string) string {
	var wrongName x509.HostnameError
	if errors.As(err, &wrongName) {
		host, _, _ := net.SplitHostPort(address)
		names := wrongName.Certificate.DNSNames
		if len(names) == 0 {
			return "Its certificate is not made out to " + host + "."
		}
		if len(names) > 3 {
			names = names[:3]
		}
		return "Its certificate is made out to " + strings.Join(names, ", ") + " and not to " + host +
			". Try one of those names as the address."
	}
	return "Its certificate is not trusted (self signed, expired or incomplete)."
}

// getJoin asks a server's NetherNet join endpoint. It returns the HTTP status
// code and the server status in the answer, nil if there is no usable one.
func getJoin(ctx context.Context, base string, tlsConf *tls.Config) (int, *Status, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/join", nil)
	if err != nil {
		return 0, nil, err
	}
	c := http.Client{
		Transport: &http.Transport{
			TLSClientConfig:        tlsConf,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 16 << 10,
		},
		// A server must not be able to point this device at other addresses.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil, nil
	}
	var j struct {
		Version             string
		Players, MaxPlayers int32
	}
	// Real answers have about 300 bytes; more than 4 KiB is cut off and refused.
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if err != nil || json.Unmarshal(b, &j) != nil {
		return res.StatusCode, nil, nil
	}
	return res.StatusCode, &Status{Version: j.Version, Players: int(j.Players), MaxPlayers: int(j.MaxPlayers)}, nil
}
