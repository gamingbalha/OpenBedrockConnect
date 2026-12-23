package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// State is what the Debian service remembers between restarts: the
// favourites and which of them are running.
type State struct {
	Version    int         `json:"version"`
	Favourites []Favourite `json:"favourites"`
	Running    []string    `json:"running"`
}

// LoadState reads the state file. A missing file is an empty state; an
// unreadable one is an error, so a broken file is never overwritten with
// an empty list.
func LoadState(path string) (State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Version: 1}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, fmt.Errorf("%s is not a valid state file: %w", path, err)
	}
	if s.Version != 1 {
		return State{}, fmt.Errorf("%s: unsupported state version %d", path, s.Version)
	}
	return s, nil
}

// SaveState writes the state file atomically with mode 0600.
func SaveState(path string, s State) error {
	s.Version = 1
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// WriteFileAtomic writes data to path via a temp file and rename, mode 0600.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil { // on disk before the rename, so a power cut can't leave an empty file
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
