//go:build !controlplane

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateServicePaths(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		s := clientService{home: t.TempDir(), platform: platform, exe: "/my & 30% user/synaxis", server: "https://example.org", name: "desk", path: "/bin"}
		raw, err := s.render()
		if err != nil {
			t.Fatal(err)
		}
		args, err := serviceArgs(platform, []byte(raw))
		if err != nil || args[0] != s.exe || args[2] != s.name || args[4] != s.server {
			t.Fatal(err, args)
		}
		if _, err := serviceArgs(platform, []byte(strings.Replace(raw, serviceMarker, "", 1))); err == nil {
			t.Fatal("foreign service")
		}
	}
}
func TestUpdateSwap(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "synaxis")
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := os.WriteFile(target, []byte("original"), 0755); err != nil {
		t.Fatal(err)
	}
	swap := func(v string, ok bool) error {
		tmp := filepath.Join(t.TempDir(), "candidate")
		if err := os.WriteFile(tmp, []byte(v), 0755); err != nil {
			t.Fatal(err)
		}
		return replaceClient(target, tmp, func() error {
			if read(target) != v {
				t.Fatal("activation ran before swap")
			}
			if !ok {
				return errors.New("unhealthy")
			}
			return nil
		})
	}
	if err := swap("bad", false); !errors.Is(err, errRestored) || read(target) != "original" {
		t.Fatal(err)
	}
	if err := swap("new", true); err != nil || read(target) != "new" || read(target+".previous") != "original" {
		t.Fatal(err)
	}
}
func TestUpdateArchive(t *testing.T) {
	var r clientRelease
	raw := `{"assets":[{"name":"` + r.archive() + `","digest":"sha256:` + strings.Repeat("a", 64) + `"}]}`
	if json.Unmarshal([]byte(raw), &r) != nil {
		t.Fatal("json")
	}
	if _, err := r.digest(); err != nil {
		t.Fatal(err)
	}
	r.Assets = append(r.Assets, r.Assets...)
	if _, err := r.digest(); err == nil {
		t.Fatal("duplicate")
	}
	for _, kind := range []byte{tar.TypeReg, tar.TypeSymlink} {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		h := &tar.Header{Name: "synaxis", Typeflag: kind}
		if kind == tar.TypeReg {
			h.Size = 4
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size != 0 {
			tw.Write([]byte("test"))
		}
		tw.Close()
		gz.Close()
		if err := unpackClient(&buf, filepath.Join(t.TempDir(), "client")); (err == nil) != (kind == tar.TypeReg) {
			t.Fatal(err)
		}
	}
}
