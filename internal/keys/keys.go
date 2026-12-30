// Package keys loads the ES256 key that signs visitor passes.
package keys

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func path() (string, error) {
	p := os.Getenv("KEY_PATH")
	if p == "" {
		return "", errors.New("KEY_PATH is not set")
	}
	return p, nil
}

// Load reads the signing key from KEY_PATH.
func Load() (*ecdsa.PrivateKey, error) {
	p, err := path()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s: not a PEM file", p)
	}
	k, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if k.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%s: ES256 needs a P-256 key", p)
	}
	return k, nil
}

// LoadOrGenerate creates the key only when the file does not exist. A damaged
// file is an error: replacing it would silently void every pass already sent.
func LoadOrGenerate() (*ecdsa.PrivateKey, error) {
	k, err := Load()
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return k, err
	}
	p, err := path()
	if err != nil {
		return nil, err
	}
	k, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// The edge polls this path, so the file must appear complete. CreateTemp uses 0600.
	tmp, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	if err := pem.Encode(tmp, &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return nil, err
	}
	// Link fails if another process created the key first; then both use that one.
	if err := os.Link(tmp.Name(), p); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return Load()
}

func Public(k *ecdsa.PrivateKey) *ecdsa.PublicKey { return &k.PublicKey }
