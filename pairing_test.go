package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPairingLifecycle(t *testing.T) {
	dir := t.TempDir()
	ctx := t.Context()
	static := map[string]string{"reserved": strings.Repeat("k", 32)}
	p, err := newPairs(nil, dir, static)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	key := strings.Repeat("a", 64)
	in := pairInput{Action: "request", Name: "desk", Digest: pairDigest(key)}
	request := func(req pairInput, want int) pair {
		t.Helper()
		out, status := p.change(ctx, req, now)
		if status != want {
			t.Fatalf("%s got %d expected %d", req.Action, status, want)
		}
		if len(out) == 0 {
			return pair{}
		}
		if out[0].Digest != "" {
			t.Fatal("digest exposed")
		}
		return out[0]
	}
	request(pairInput{Action: "request", Name: "reserved", Digest: in.Digest}, 409)
	row := request(in, 200)
	request(in, 409)
	req := httptest.NewRequest("GET", "/stream/desk", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if p.allows(req, "desk", static) {
		t.Fatal("pending client authorized")
	}
	approve := pairInput{Action: "approve", Name: "desk", ID: row.ID}
	now = now.Add(5 * time.Minute)
	request(approve, 409)
	row = request(in, 200)
	request(approve, 409)
	approve.ID = row.ID
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, code := p.change(ctx, approve, now); code == 200 {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".pairings.json"))
	if strings.Contains(string(data), key) {
		t.Fatal("plaintext saved")
	}
	p, err = newPairs(nil, dir, static)
	if err != nil || !p.allows(req, "desk", static) || p.allows(req, "other", static) {
		t.Fatal("restore", err)
	}
	req.Header.Set("Authorization", "Bearer "+in.Digest)
	if p.allows(req, "desk", static) {
		t.Fatal("digest used as a key")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	request(pairInput{Action: "revoke", Name: "desk", ID: row.ID}, 200)
	if p.allows(req, "desk", static) {
		t.Fatal("revoked client authorized")
	}
	request(in, 409)
}
func TestPairingOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	p, _ := newPairs(nil, dir, nil)
	a := newAccounts(nil, dir, "")
	admin := strings.Repeat("k", 30)
	mux := p.routes(http.NotFoundHandler(), a, admin)
	check := func(method, path, action, token string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(action))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
	}
	check("GET", "/auth/pairings", "", "", 403)
	check("GET", "/auth/pairings", "", admin, 200)
	check("POST", "/pair", `{"Action":"approve"}`, "", 400)
	check("POST", "/auth/pairings", `{"Action":"approve"}`, "", 403)
	payload, _ := json.Marshal(pairInput{Action: "request", Name: "Mac", Digest: pairDigest("sample")})
	check("POST", "/pair", string(payload), "", 200)
	items, _ := p.change(context.Background(), pairInput{}, time.Now())
	deny, _ := json.Marshal(pairInput{Action: "reject", Name: "Mac", ID: items[0].ID})
	check("POST", "/auth/pairings", string(deny), admin, 200)
}
