package main

import (
	"path/filepath"
	"testing"
)

func TestParseServerFlag(t *testing.T) {
	cases := []struct {
		in, name, host string
		port           int
		ok             bool
	}{
		{"A=h:1", "A", "h", 1, true},
		{"A=h", "A", "h", 19132, true},
		{"A=[::1]:5", "A", "::1", 5, true},
		{"My Server=play.example.com:19133", "My Server", "play.example.com", 19133, true},
		{"=h:1", "", "", 0, false},
		{"A", "", "", 0, false},
		{"A=h:x", "", "", 0, false},
		{"A=", "", "", 0, false},
	}
	for _, c := range cases {
		n, h, p, err := parseServerFlag(c.in)
		if (err == nil) != c.ok || (c.ok && (n != c.name || h != c.host || p != c.port)) {
			t.Errorf("parseServerFlag(%q) = %q %q %d %v", c.in, n, h, p, err)
		}
	}
}

func TestLoadOrAddFavouritesStable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "favourites.json")
	a, err := loadOrAddFavourites(p, []string{"Creative=play.example.com", "Survival=10.0.0.9:19200"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadOrAddFavourites(p, []string{"Survival=10.0.0.9:19200"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 2 || len(b) != 1 {
		t.Fatalf("got %d and %d favourites", len(a), len(b))
	}
	if b[0].ID != a[1].ID || b[0].GUID != a[1].GUID {
		t.Fatalf("favourite not reused: %+v vs %+v", b[0], a[1])
	}
}

func TestLoadOrAddFavouritesRejectsBadSpec(t *testing.T) {
	p := filepath.Join(t.TempDir(), "favourites.json")
	if _, err := loadOrAddFavourites(p, []string{"Bad=host:99999"}); err == nil {
		t.Fatal("invalid port accepted")
	}
}
