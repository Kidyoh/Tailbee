// Package secrets encrypts small values at rest (alert channel credentials) with
// AES-256-GCM.
//
// The key comes from TAILBEE_SECRET_KEY when set, otherwise from secret.key in the data
// directory, created on first start. Keeping the key outside the data volume (the env var)
// means a copy of the volume or a backup of meta.db does not expose credentials.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Prefix marks a sealed value.
const Prefix = "enc:v1:"

// KeyFile is the generated key's name inside the data directory.
const KeyFile = "secret.key"

// Box seals and opens values with one key.
type Box struct{ aead cipher.AEAD }

// New builds a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secret key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// ParseKey accepts a base64-encoded 32-byte key, or any other string as a passphrase
// (stretched with SHA-256; use a long random one).
func ParseKey(s string) []byte {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == 32 {
			return b
		}
	}
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// LoadKey returns the key from env (if non-empty) or the key file in dir, creating the file
// with a random key when missing. The second result says where the key came from.
func LoadKey(dir, env string) ([]byte, string, error) {
	if env != "" {
		return ParseKey(env), "TAILBEE_SECRET_KEY", nil
	}
	path := filepath.Join(dir, KeyFile)
	if b, err := os.ReadFile(path); err == nil {
		return ParseKey(string(b)), path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", fmt.Errorf("read %s: %w", path, err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, "", fmt.Errorf("write %s: %w", path, err)
	}
	return key, path, nil
}

// Seal encrypts plaintext and returns a prefixed, base64 string.
func (b *Box) Seal(plaintext []byte) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, plaintext, nil)
	return Prefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// Open decrypts a value produced by Seal.
func (b *Box) Open(s string) ([]byte, error) {
	if !IsSealed(s) {
		return nil, errors.New("value is not sealed")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(s, Prefix))
	if err != nil {
		return nil, fmt.Errorf("decode sealed value: %w", err)
	}
	n := b.aead.NonceSize()
	if len(raw) < n {
		return nil, errors.New("sealed value too short")
	}
	pt, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return nil, errors.New("cannot decrypt (wrong or changed secret key?)")
	}
	return pt, nil
}

// IsSealed reports whether s was produced by Seal.
func IsSealed(s string) bool { return strings.HasPrefix(s, Prefix) }
