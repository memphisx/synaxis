//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The trust anchor comes exclusively from the machine owner. In particular,
// release metadata cannot supply a replacement public key or disable a pin.
func publisherKey() (ed25519.PublicKey, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(home, ".synaxis", "publisher.pem")
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 4096 || fi.Mode()&0022 != 0 {
		return nil, errors.New("invalid publisher key file or permissions")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("expected one PEM public key")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := pub.(ed25519.PublicKey)
	if err != nil || !ok {
		return nil, errors.New("expected Ed25519 publisher public key")
	}
	return key, nil
}
func (r clientRelease) verifyPublisher(ctx context.Context) error {
	key, err := publisherKey()
	if err != nil || key == nil {
		return err
	}
	fetch := func(name string, limit int64) ([]byte, error) {
		body, err := releaseGet(ctx, releaseRoot+r.Tag+"/"+name)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		data, err := io.ReadAll(io.LimitReader(body, limit+1))
		if err != nil || int64(len(data)) > limit {
			return nil, errors.New("invalid signed manifest size")
		}
		return data, nil
	}
	manifest, err := fetch("SYNAXIS-SHA256", 16384)
	if err != nil {
		return errors.New("publisher manifest unavailable")
	}
	signature, err := fetch("SYNAXIS-SHA256.sig", ed25519.SignatureSize)
	if err != nil || !ed25519.Verify(key, manifest, signature) {
		return errors.New("publisher signature missing or invalid")
	}
	digest, err := r.digest()
	if err != nil {
		return err
	}
	lines := strings.Split(string(manifest), "\n")
	if len(lines) < 2 || lines[0] != r.Tag {
		return errors.New("publisher manifest version mismatch")
	}
	matches := 0
	for _, line := range lines[1:] {
		if strings.HasSuffix(line, "  "+r.archive()) {
			if line != digest+"  "+r.archive() {
				return errors.New("publisher digest mismatch")
			}
			matches++
		}
	}
	if matches != 1 {
		return errors.New("missing or duplicate signed archive")
	}
	return nil
}
