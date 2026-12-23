package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	f, _ := NewFavourite("A", "a.example.com", 19132)
	in := State{Version: 1, Favourites: []Favourite{f}, Running: []string{f.ID}}
	if err := SaveState(p, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadState(p)
	if err != nil {
		t.Fatal(err)
	}
	if out.Version != 1 || len(out.Favourites) != 1 || out.Favourites[0] != f || len(out.Running) != 1 || out.Running[0] != f.ID {
		t.Fatalf("got %+v", out)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", fi.Mode().Perm())
		}
	}
}

func TestLoadStateMissingFile(t *testing.T) {
	s, err := LoadState(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || s.Version != 1 || len(s.Favourites) != 0 || len(s.Running) != 0 {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestLoadStateCorrupt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(p, []byte("garbage"), 0o600)
	if _, err := LoadState(p); err == nil {
		t.Fatal("corrupt state accepted")
	}
	if b, _ := os.ReadFile(p); string(b) != "garbage" {
		t.Fatal("corrupt state file was changed")
	}
}

func TestImportReplacesUnusableIDs(t *testing.T) {
	data := []byte(`{"version":1,"favourites":[
		{"id":"my server","name":"A","host":"a.example.com","port":19132,"guid":0},
		{"id":"../x","name":"B","host":"b.example.com","port":19132,"guid":-5}]}`)
	favs, err := ImportFavourites(nil, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(favs) != 2 {
		t.Fatalf("got %d favourites", len(favs))
	}
	for _, f := range favs {
		if !keyIDPattern.MatchString(f.ID) || f.GUID <= 0 {
			t.Errorf("unusable favourite kept: %+v", f)
		}
	}
}

func TestManagerRejectsZeroGUID(t *testing.T) {
	m := newTestManager(t, "127.0.0.1:0")
	f := mustFav(t, "A", "a.example.com", 19132)
	f.GUID = 0
	if err := m.Start(f); err == nil {
		t.Fatal("started a favourite with GUID 0")
	}
	if len(m.List()) != 0 {
		t.Fatal("listed")
	}
}
