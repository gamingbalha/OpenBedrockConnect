package core

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Favourite is a saved server that can be shown as a LAN world.
type Favourite struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	// GUID identifies the LAN world to consoles; it stays fixed so the world
	// looks the same across restarts.
	GUID int64 `json:"guid"`
}

// FavouritesFile is the import/export format shared by all versions.
type FavouritesFile struct {
	Version    int         `json:"version"`
	Favourites []Favourite `json:"favourites"`
}

const maxImportSize = 1 << 20

var hostLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// NewFavourite validates the input and assigns a fresh ID and GUID.
func NewFavourite(name, host string, port int) (Favourite, error) {
	f := Favourite{Name: strings.TrimSpace(name), Host: strings.TrimSpace(host), Port: port}
	if err := f.Validate(); err != nil {
		return Favourite{}, err
	}
	f.ID, f.GUID = newUUID(), newGUID()
	return f, nil
}

// Validate checks name, host and port.
func (f Favourite) Validate() error {
	n := utf8.RuneCountInString(f.Name)
	switch {
	case n == 0:
		return errors.New("name is empty")
	case n > 32:
		return errors.New("name is longer than 32 characters")
	case strings.ContainsAny(f.Name, ";\r\n"):
		return errors.New("name must not contain ';' or line breaks")
	}
	if !validHost(f.Host) {
		return fmt.Errorf("%q is not a valid hostname or IP address", f.Host)
	}
	if f.Port < 1 || f.Port > 65535 {
		return fmt.Errorf("port %d is not between 1 and 65535", f.Port)
	}
	return nil
}

func validHost(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(strings.TrimSuffix(h, "."), ".") {
		if !hostLabel.MatchString(l) {
			return false
		}
	}
	return true
}

// ExportFavourites writes favourites in the version-1 file format.
func ExportFavourites(favs []Favourite) ([]byte, error) {
	if favs == nil {
		favs = []Favourite{}
	}
	return json.MarshalIndent(FavouritesFile{Version: 1, Favourites: favs}, "", "  ")
}

// ImportFavourites merges a favourites file into existing and returns the
// combined list. An entry whose ID matches an existing entry for the same
// server replaces it; an ID clash with a different server gets a new ID.
func ImportFavourites(existing []Favourite, data []byte) ([]Favourite, error) {
	if len(data) > maxImportSize {
		return nil, errors.New("file is larger than 1 MiB")
	}
	var file FavouritesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("not a favourites file: %w", err)
	}
	if file.Version != 1 {
		return nil, fmt.Errorf("unsupported favourites file version %d", file.Version)
	}
	for i, f := range file.Favourites {
		if err := f.Validate(); err != nil {
			return nil, fmt.Errorf("favourite %d (%q): %w", i, f.Name, err)
		}
	}
	out := append([]Favourite(nil), existing...)
	for _, f := range file.Favourites {
		if f.GUID <= 0 {
			f.GUID = newGUID()
		}
		idx := -1
		for i := range out {
			if out[i].ID == f.ID {
				idx = i
				break
			}
		}
		switch {
		case !keyIDPattern.MatchString(f.ID): // empty, or unusable as a key file name
			f.ID = newUUID()
			out = append(out, f)
		case idx >= 0 && out[idx].Host == f.Host && out[idx].Port == f.Port:
			out[idx] = f
		case idx >= 0:
			f.ID = newUUID()
			out = append(out, f)
		default:
			out = append(out, f)
		}
	}
	return out, nil
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func newGUID() int64 {
	var b [8]byte
	rand.Read(b[:])
	v := int64(binary.BigEndian.Uint64(b[:]) >> 1)
	if v == 0 {
		v = 1
	}
	return v
}
