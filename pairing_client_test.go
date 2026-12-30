//go:build !controlplane

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClientPairAndReconnect(t *testing.T) {
	dir := t.TempDir()
	p, _ := newPairs(nil, "", nil)
	srv := httptest.NewServer(p.routes(http.NotFoundHandler(), newAccounts(nil, dir, ""), strings.Repeat("x", 30)))
	defer srv.Close()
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
