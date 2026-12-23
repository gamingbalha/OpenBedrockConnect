package core

import (
	"crypto/elliptic"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const testFavID = "0b7c3e9a-1111-4222-8333-444455556666"

func TestIdentityKeyStable(t *testing.T) {
	dir := t.TempDir()
	k1, err := LoadOrCreateIdentityKey(dir, testFavID)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := LoadOrCreateIdentityKey(dir, testFavID)
	if err != nil {
		t.Fatal(err)
	}
	if !k1.Equal(k2) {
		t.Fatal("second load returned a different key")
	}
	if k1.Curve != elliptic.P384() {
		t.Fatalf("curve %v, want P-384", k1.Curve.Params().Name)
	}
}

func TestIdentityKeyFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix file modes")
	}
	dir := filepath.Join(t.TempDir(), "keys")
	if _, err := LoadOrCreateIdentityKey(dir, testFavID); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, testFavID+".key"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v, want 0600", fi.Mode().Perm())
	}
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Fatalf("key dir mode %v, want 0700", di.Mode().Perm())
	}
}

func TestIdentityKeyRegeneratesWhenCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, testFavID+".key"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	k1, err := LoadOrCreateIdentityKey(dir, testFavID)
	if err != nil {
		t.Fatal(err)
	}
	if k1.Curve != elliptic.P384() {
		t.Fatal("not a P-384 key")
	}
	k2, err := LoadOrCreateIdentityKey(dir, testFavID)
	if err != nil {
		t.Fatal(err)
	}
	if !k1.Equal(k2) {
		t.Fatal("regenerated key was not saved")
	}
}

func TestIdentityKeyRejectsBadID(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "keys")
	for _, id := range []string{"", "../x", "a/b", `a\b`, "..", "x.key"} {
		if _, err := LoadOrCreateIdentityKey(dir, id); err == nil {
			t.Errorf("id %q accepted", id)
		}
	}
	// The ID is checked before anything touches the disk.
	if entries, _ := os.ReadDir(parent); len(entries) != 0 {
		t.Fatalf("something was created next to the key dir: %v", entries)
	}
}
