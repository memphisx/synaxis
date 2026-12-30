//go:build !controlplane

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestClientPairAndReconnect(t *testing.T) {
	for _, mode := range []string{"fresh", "expired"} {
		t.Run(mode, func(t *testing.T) { checkClientPair(t, mode == "expired") })
	}
}

func checkClientPair(t *testing.T, expired bool) {
	dir := t.TempDir()
	p, _ := newPairs(nil, "", nil)
	srv := httptest.NewServer(p.routes(http.NotFoundHandler(), newAccounts(nil, dir, ""), strings.Repeat("x", 30)))
	defer srv.Close()
	if expired {
		path := pairedFile(dir, "laptop", srv.URL)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := saveJSON(path+".pending", pendingPair{ID: strings.Repeat("a", 26), Key: strings.Repeat("b", 64)}); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	result := make(chan error, 1)
	go func() {
		key, err := clientPair(ctx, dir, "laptop", srv.URL, io.Discard, time.Millisecond)
		if key == "" && err == nil {
			t.Error("missing key")
		}
		result <- err
	}()
	for i := 0; i < 200; i++ {
		rows, _ := p.change(ctx, pairInput{}, time.Now())
		if len(rows) == 1 {
			if _, code := p.change(ctx, pairInput{Action: "approve", Name: "laptop", ID: rows[0].ID}, time.Now()); code != 200 {
				t.Fatal(code)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("pairing timeout")
	}
	srv.Close()
	key, err := clientPair(ctx, dir, "laptop", srv.URL+"/", io.Discard, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/stream/laptop", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if !p.allows(req, "laptop", nil) {
		t.Fatal("reconnect failed")
	}
	path := pairedFile(dir, "laptop", srv.URL)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 || path != (clientService{home: dir, name: "laptop", server: srv.URL}).keyFile() {
		t.Fatal("private service credential")
	}
	if path == pairedFile(dir, "laptop", "http://other") || path == pairedFile(dir, "other", srv.URL) {
		t.Fatal("scope")
	}
}

func TestFirstServicePairing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	for _, bin := range []string{"launchctl", "systemctl"} {
		if err := os.WriteFile(filepath.Join(home, bin), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := newPairs(nil, "", nil)
	mux := p.routes(http.NotFoundHandler(), newAccounts(nil, home, ""), strings.Repeat("z", 32))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		rows, _ := p.change(t.Context(), pairInput{}, time.Now())
		if len(rows) == 1 && rows[0].State == "pending" {
			p.change(t.Context(), pairInput{Action: "approve", Name: "desk", ID: rows[0].ID}, time.Now())
		}
	}))
	defer srv.Close()
	if err := manageClient("install", "desk", srv.URL, false); err != nil {
		t.Fatal(err)
	}
	s := clientService{platform: runtime.GOOS, home: home, server: srv.URL, name: "desk"}
	file, err := os.ReadFile(s.file())
	if err != nil || !strings.Contains(string(file), pairedFile(home, "desk", srv.URL)) {
		t.Fatal("paired service missing key path", err)
	}
	key, err := os.ReadFile(s.keyFile())
	if err != nil || strings.Contains(string(file), strings.TrimSpace(string(key))) {
		t.Fatal("credential embedded in service")
	}
}
