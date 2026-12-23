package web

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndCheck(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("hash format %q", h)
	}
	if !CheckPassword("correct horse", h) || CheckPassword("wrong", h) || CheckPassword("correct horse", "garbage") {
		t.Fatal("check gave a wrong answer")
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Fatal("same salt used twice")
	}
}

func TestGeneratePassword(t *testing.T) {
	a, b := GeneratePassword(), GeneratePassword()
	if len(a) != 16 || a == b || strings.ContainsAny(a, "0O1lI") {
		t.Fatalf("got %q and %q", a, b)
	}
}

func TestWritePasswordFileOwner(t *testing.T) {
	p := filepath.Join(t.TempDir(), "password")
	uid := -1
	if runtime.GOOS != "windows" && os.Geteuid() == 0 {
		uid = 65534 // nobody
	}
	if err := WritePasswordFile(p, "hash", uid, uid); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "hash" {
		t.Fatalf("content %q", b)
	}
	if runtime.GOOS == "windows" {
		return
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	if uid >= 0 && fileUID(fi) != uid {
		t.Fatalf("owner %d, want %d", fileUID(fi), uid)
	}
}

func TestSessionsExpire(t *testing.T) {
	s := newSessions(50 * time.Millisecond)
	tok, csrf := s.create("hash-1")
	if got, ok := s.get(tok, "hash-1"); !ok || got != csrf {
		t.Fatal("fresh session not found")
	}
	time.Sleep(100 * time.Millisecond)
	if _, ok := s.get(tok, "hash-1"); ok {
		t.Fatal("expired session still valid")
	}
	tok2, _ := s.create("hash-1")
	s.drop(tok2)
	if _, ok := s.get(tok2, "hash-1"); ok {
		t.Fatal("dropped session still valid")
	}
	tok3, _ := s.create("hash-1")
	if _, ok := s.get(tok3, "hash-2"); ok {
		t.Fatal("session survived a password change")
	}
	if _, ok := s.get(tok3, "hash-1"); ok {
		t.Fatal("session came back with the old password")
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(5, time.Minute)
	now := time.Now()
	for i := 0; i < 5; i++ {
		if !l.allow("1.1.1.1", now) {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if l.allow("1.1.1.1", now) {
		t.Fatal("6th attempt allowed")
	}
	if !l.allow("2.2.2.2", now) {
		t.Fatal("other IP refused")
	}
	if !l.allow("1.1.1.1", now.Add(61*time.Second)) {
		t.Fatal("still refused after the window")
	}
}

func TestLimiterForgetsOldAddresses(t *testing.T) {
	l := newLimiter(5, time.Minute)
	now := time.Now()
	l.allow("10.0.0.1", now)
	l.allow("10.0.0.2", now.Add(2*time.Minute))
	if _, ok := l.m["10.0.0.1"]; ok || len(l.m) != 1 {
		t.Fatalf("stale entries kept: %v", l.m)
	}
}
