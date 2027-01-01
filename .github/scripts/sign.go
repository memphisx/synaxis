// Sign the verified release checksums. The signing key never needs a file on the runner.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"log"
	"os"
	"regexp"
)

func key(name, kind string) []byte {
	block, rest := pem.Decode([]byte(os.Getenv(name)))
	if block == nil || block.Type != kind || len(bytes.TrimSpace(rest)) != 0 {
		log.Fatalf("expected one PEM %s in %s", kind, name)
	}
	return block.Bytes
}

func main() {
	tag := os.Getenv("TAG")
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		log.Fatal("invalid release tag")
	}
	secret, err := x509.ParsePKCS8PrivateKey(key("SYNAXIS_SIGNING_KEY", "PRIVATE KEY"))
	priv, ok := secret.(ed25519.PrivateKey)
	if err != nil || !ok {
		log.Fatal("expected an Ed25519 PKCS#8 signing key")
	}
	public, err := x509.ParsePKIXPublicKey(key("SYNAXIS_PUBLISHER_KEY", "PUBLIC KEY"))
	pub, ok := public.(ed25519.PublicKey)
	if err != nil || !ok {
		log.Fatal("expected an Ed25519 publisher public key")
	}
	sums, err := os.ReadFile("SHA256SUMS")
	if err != nil || len(sums) == 0 {
		log.Fatal("missing or empty SHA256SUMS")
	}
	manifest := append([]byte(tag+"\n"), sums...)
	signature := ed25519.Sign(priv, manifest)
	if !ed25519.Verify(pub, manifest, signature) {
		log.Fatal("publisher key does not match the signing key")
	}
	if err := os.WriteFile("SYNAXIS-SHA256", manifest, 0644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("SYNAXIS-SHA256.sig", signature, 0644); err != nil {
		log.Fatal(err)
	}
}
