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
	"time"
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

func TestUpdatePolicy(t *testing.T) {
	s := clientService{home: t.TempDir(), name: "desk"}
	if s.policy() != "manual" || s.checkManaged("v1.2.3") == nil {
		t.Fatal("must opt in")
	}
	if err := s.configureUpdates([]string{"managed"}); err != nil {
		t.Fatal(err)
	}
	if s.checkManaged("v1.2.3") != nil || s.checkManaged("http://example.invalid") == nil {
		t.Fatal("release validation")
	}
	state := updateStatus{Policy: "managed", Available: "v1.2.3"}
	if !state.accepts("check") || !state.accepts("install:v1.2.3") || state.accepts("install:v1.1.0") || state.accepts("--local") {
		t.Fatal("wrong action")
	}
	state.Development = true
	if state.accepts("install:v1.2.3") {
		t.Fatal("development build exposed")
	}
}

func TestUpdateWindow(t *testing.T) {
	s := clientService{home: t.TempDir(), name: "desk"}
	now := time.Now().UTC()
	end := now.Add(time.Hour)
	if err := s.configureUpdates([]string{"automatic"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.windowEnd(now); err == nil {
		t.Fatal("missing window")
	}
	if err := saveJSON(filepath.Join(s.home, ".synaxis", "capacity-desk.json"), launchPolicy{Limit: 12, Maintenance: &maintenanceWindow{Start: now, End: end}}); err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Time{now.Add(-time.Second), now, end.Add(-time.Second), end} {
		until, err := s.windowEnd(at)
		if (err == nil) != (!at.Before(now) && at.Before(end)) || err == nil && !until.Equal(end) {
			t.Fatal(at, until, err)
		}
	}
}

func TestUpdateStartupDrain(t *testing.T) {
	s := clientService{home: t.TempDir(), name: "desk"}
	dir := s.updateDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := updateLock(filepath.Join(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "request"), []byte(strings.Repeat("a", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	a := agent{jobs: []*proc{{Session: &Session{Status: "running"}}}}
	a.pollService(s)
	raw, err := os.ReadFile(filepath.Join(dir, "reply"))
	var r updateReply
	if err != nil || json.Unmarshal(raw, &r) != nil || !r.Busy || !a.updateDrain || !a.updates.Draining || r.Heartbeat == 0 {
		t.Fatal("startup failed to honor update lock", err)
	}
	lock.Close()
	a.pollService(s)
	if a.updateDrain || a.updates.Draining {
		t.Fatal("stale request blocked launches")
	}
}
