package core

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// keyIDPattern keeps favourite IDs (which may come from an imported file)
// from reaching outside the key directory.
var keyIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// LoadOrCreateIdentityKey returns the saved NetherNet server identity key for
// a favourite, creating it if it is missing or unreadable. Keeping the key
// stable stops consoles from treating the world as new after every restart.
// The key is stored as dir/<favID>.key with mode 0600 and is never exported.
func LoadOrCreateIdentityKey(dir, favID string) (*ecdsa.PrivateKey, error) {
	if !keyIDPattern.MatchString(favID) {
		return nil, fmt.Errorf("invalid favourite ID %q for a key file", favID)
	}
	path := KeyPath(dir, favID)
	if b, err := os.ReadFile(path); err == nil {
		if blk, _ := pem.Decode(b); blk != nil {
			if k, err := x509.ParseECPrivateKey(blk.Bytes); err == nil && k.Curve == elliptic.P384() {
				return k, nil
			}
		}
	}

	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := WriteFileAtomic(path, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})); err != nil {
		return nil, err
	}
	return k, nil
}

// KeyPath is where the identity key of a favourite is stored.
func KeyPath(dir, favID string) string { return filepath.Join(dir, favID+".key") }
