//go:build !controlplane

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSignerAndPinnedUpdater(t *testing.T) {
	home := t.TempDir()
	signer := filepath.Join(home, "sign")
	if out, err := exec.Command("go", "build", "-o", signer, ".github/scripts/sign.go").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Setenv("HOME", home)
	r := clientRelease{Tag: "v1.2.3"}
	digest := strings.Repeat("a", 64)
	r.Assets = append(r.Assets, struct{ Name, Digest string }{r.archive(), "sha256:" + digest})
	dir := filepath.Join(home, "memphisx/synaxis/releases/download", r.Tag)
	for _, path := range []string{dir, filepath.Join(home, ".synaxis")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	sums := []byte(digest + "  " + r.archive() + "\n")
	write(filepath.Join(dir, "SHA256SUMS"), sums)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	secret := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	encode := func(k ed25519.PublicKey) []byte {
		data, err := x509.MarshalPKIXPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data})
	}
	sign := func(public []byte) error {
		cmd := exec.Command(signer)
		cmd.Dir = dir
		cmd.Env = []string{"TAG=" + r.Tag, "SYNAXIS_SIGNING_KEY=" + string(secret), "SYNAXIS_PUBLISHER_KEY=" + string(public)}
		return cmd.Run()
	}
	if sign(encode(make(ed25519.PublicKey, 32))) == nil {
		t.Fatal("accepted mismatched key")
	}
	if err := sign(encode(pub)); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(home, ".synaxis/publisher.pem"), encode(pub))
	path := filepath.Join(dir, "SYNAXIS-SHA256")
	manifest, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(manifest, append([]byte(r.Tag+"\n"), sums...)) {
		t.Fatal("unexpected manifest")
	}
	old := releaseHTTP
	releaseHTTP = &http.Client{Transport: http.NewFileTransport(http.Dir(home))}
	defer func() { releaseHTTP = old }()
	if err := r.verifyPublisher(t.Context()); err != nil {
		t.Fatal(err)
	}
	write(path, append(manifest, 'x'))
	if err := r.verifyPublisher(t.Context()); err == nil {
		t.Fatal("accepted changed manifest")
	}
}
