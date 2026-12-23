package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

// Argon2id parameters, fixed in the stored string.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
)

var b64 = base64.RawStdEncoding

// HashPassword returns an Argon2id PHC string for pw.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// CheckPassword reports whether pw matches an Argon2id PHC string.
var hashSlots = make(chan struct{}, 2)

func CheckPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var v int
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 || m > 1<<20 || t > 10 {
		return false
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	hashSlots <- struct{}{} // each check takes up to 64 MiB: cap how many run at once
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	<-hashSlots
	return subtle.ConstantTimeCompare(got, want) == 1
}

// passwordChars leaves out look-alikes (0 O 1 l I).
const passwordChars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// GeneratePassword returns a random 16-character password.
func GeneratePassword() string {
	b := make([]byte, 16)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(passwordChars))))
		if err != nil {
			panic(err) // crypto/rand does not fail on supported platforms
		}
		b[i] = passwordChars[n.Int64()]
	}
	return string(b)
}

// WritePasswordFile stores the hash with mode 0600. With uid >= 0 the file is
// handed to that user, so the service can read a hash that root wrote.
func WritePasswordFile(path, encoded string, uid, gid int) error {
	if err := core.WriteFileAtomic(path, []byte(encoded)); err != nil {
		return err
	}
	if uid >= 0 {
		// Lchown: the folder belongs to the service user, who could swap the file
		// for a symlink to a system file; root must never chown through it.
		return os.Lchown(path, uid, gid)
	}
	return nil
}

func randomToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sessions keeps logins in memory; a restart logs everyone out.
type sessions struct {
	ttl time.Duration
	mu  sync.Mutex
	m   map[string]session
}

type session struct {
	csrf    string
	pw      string // password hash at login: a new password ends the session
	expires time.Time
}

func newSessions(ttl time.Duration) *sessions {
	return &sessions{ttl: ttl, m: map[string]session{}}
}

func (s *sessions) create(pw string) (token, csrf string) {
	token, csrf = randomToken(), randomToken()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.m {
		if now.After(v.expires) {
			delete(s.m, k)
		}
	}
	s.m[token] = session{csrf: csrf, pw: pw, expires: now.Add(s.ttl)}
	return token, csrf
}

// get returns the session's CSRF token. A session that expired or was made
// with another password than pw (the current hash) is ended.
func (s *sessions) get(token, pw string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[token]
	if !ok {
		return "", false
	}
	if time.Now().After(v.expires) || !subtleEq(v.pw, pw) {
		delete(s.m, token)
		return "", false
	}
	return v.csrf, true
}

func (s *sessions) drop(token string) {
	s.mu.Lock()
	delete(s.m, token)
	s.mu.Unlock()
}

// dropAll ends every session (used after a password change).
func (s *sessions) dropAll() {
	s.mu.Lock()
	clear(s.m)
	s.mu.Unlock()
}

// limiter allows n attempts per IP per window.
type limiter struct {
	n      int
	window time.Duration
	mu     sync.Mutex
	m      map[string][]time.Time
}

func newLimiter(n int, window time.Duration) *limiter {
	return &limiter{n: n, window: window, m: map[string][]time.Time{}}
}

func (l *limiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, ts := range l.m { // forget addresses with no recent attempt, so the map can't grow forever
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= l.window {
			delete(l.m, k)
		}
	}
	recent := l.m[ip][:0]
	for _, t := range l.m[ip] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.n {
		l.m[ip] = recent
		return false
	}
	l.m[ip] = append(recent, now)
	return true
}

func subtleEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
