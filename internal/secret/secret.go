// Package secret encrypts the keys of external providers before they go into
// the database. The key for that lies somewhere else: after installation in a
// protected credential of systemd, otherwise in a file only for this user.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const size = 32

// Box encrypts and decrypts.
type Box struct{ aead cipher.AEAD }

// Open uses the key from the credential folder of systemd or from dir.
func Open(dir string) (*Box, error) {
	path := filepath.Join(dir, "geheim.key")
	if d := os.Getenv("CREDENTIALS_DIRECTORY"); d != "" {
		path = filepath.Join(d, "geheim")
	} else if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, NewKey(), 0o600); err != nil {
			return nil, err
		}
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(key) != size {
		return nil, fmt.Errorf("%s has %d instead of %d bytes", path, len(key), size)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return &Box{aead}, err
}

// NewKey returns a random key.
func NewKey() []byte {
	key := make([]byte, size)
	rand.Read(key) // never fails since Go 1.24
	return key
}

// Seal encrypts text. purpose binds it to its place, it cannot be used elsewhere.
func (b *Box) Seal(text, purpose string) []byte {
	return b.aead.Seal(nil, nil, []byte(text), []byte(purpose))
}

// Open decrypts what Seal has made for the same purpose.
func (b *Box) Open(data []byte, purpose string) (string, error) {
	text, err := b.aead.Open(nil, nil, data, []byte(purpose))
	if err != nil {
		return "", errors.New("stored key cannot be decrypted, please enter it again")
	}
	return string(text), nil
}
