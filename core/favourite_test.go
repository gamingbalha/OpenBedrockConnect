package core

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	cases := []struct {
		name, host string
		port       int
		ok         bool
	}{
		{"", "1.2.3.4", 19132, false},
		{strings.Repeat("a", 33), "1.2.3.4", 19132, false},
		{strings.Repeat("a", 32), "1.2.3.4", 19132, true},
		{"a;b", "1.2.3.4", 19132, false},
		{"ok", "1.2.3.4", 19132, true},
		{"ok", "play.example.com", 19132, true},
		{"ok", "bad host", 19132, false},
		{"ok", "-x.com", 19132, false},
		{"ok", "", 19132, false},
		{"ok", "1.2.3.4", 0, false},
		{"ok", "1.2.3.4", 65536, false},
		{"ok", "::1", 19132, true},
	}
	for _, c := range cases {
		err := Favourite{Name: c.name, Host: c.host, Port: c.port}.Validate()
		if (err == nil) != c.ok {
			t.Errorf("Validate(%q,%q,%d) err=%v, want ok=%v", c.name, c.host, c.port, err, c.ok)
		}
	}
}

func TestNewFavouriteAssignsIDAndGUID(t *testing.T) {
	a, err := NewFavourite("A", "1.2.3.4", 19132)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewFavourite("B", "1.2.3.4", 19132)
	if len(a.ID) != 36 || a.ID == b.ID || a.GUID <= 0 || a.GUID == b.GUID {
		t.Fatalf("a=%+v b=%+v", a, b)
	}
	if _, err := NewFavourite("", "x", 1); err == nil {
		t.Fatal("invalid favourite accepted")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	a, _ := NewFavourite("A", "1.2.3.4", 19132)
	b, _ := NewFavourite("B", "play.example.com", 19133)
	data, err := ExportFavourites([]Favourite{a, b})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ImportFavourites(nil, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %+v", got)
	}
	// Importing the same file again replaces, does not duplicate.
	got, _ = ImportFavourites(got, data)
	if len(got) != 2 {
		t.Fatalf("re-import duplicated: %d entries", len(got))
	}
}

func TestImportConflictingIDGetsNewID(t *testing.T) {
	a, _ := NewFavourite("A", "1.2.3.4", 19132)
	other := a
	other.Host = "5.6.7.8"
	other.Name = "Other"
	data, _ := ExportFavourites([]Favourite{other})
	got, err := ImportFavourites([]Favourite{a}, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != a || got[1].ID == a.ID || got[1].Host != "5.6.7.8" {
		t.Fatalf("got %+v", got)
	}
}

func TestImportRejectsVersion2(t *testing.T) {
	if _, err := ImportFavourites(nil, []byte(`{"version":2,"favourites":[]}`)); err == nil {
		t.Fatal("accepted version 2")
	}
	if _, err := ImportFavourites(nil, []byte(`not json`)); err == nil {
		t.Fatal("accepted invalid json")
	}
}

func TestImportRejectsInvalidEntryWithIndex(t *testing.T) {
	data := `{"version":1,"favourites":[{"id":"x","name":"A","host":"1.2.3.4","port":19132,"guid":1},{"id":"y","name":"","host":"1.2.3.4","port":19132,"guid":2}]}`
	_, err := ImportFavourites(nil, []byte(data))
	if err == nil || !strings.Contains(err.Error(), "favourite 1") {
		t.Fatalf("err = %v", err)
	}
}

func TestImportMissingGUIDGetsOne(t *testing.T) {
	data := `{"version":1,"favourites":[{"id":"x","name":"A","host":"1.2.3.4","port":19132}]}`
	got, err := ImportFavourites(nil, []byte(data))
	if err != nil || got[0].GUID <= 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestImportTooLarge(t *testing.T) {
	big := make([]byte, 1<<20+1)
	if _, err := ImportFavourites(nil, big); err == nil {
		t.Fatal("accepted >1MiB")
	}
}
