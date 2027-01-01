//go:build !controlplane

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestClientLogPrivateAndBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client-fixture.log")
	w := &clientLog{path: path}
	if _, err := w.Write(bytes.Repeat([]byte("a"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("next")); err != nil {
		t.Fatal(err)
	}
	prev, err := os.Stat(path + ".1")
	if err != nil || prev.Size() != 1<<20 || prev.Mode().Perm() != 0600 {
		t.Fatal("rotation", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "next" {
		t.Fatal("invalid current log", err)
	}
	if err := os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	w.path = path + "-link"
	if _, err := w.Write([]byte("unexpected")); err == nil {
		t.Fatal("followed symlink")
	}
}
