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
	configured := strings.Repeat("s", 32)
	p, _ := newPairs(nil, dir, map[string]string{"Atlas": configured})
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
		if strings.Contains(w.Body.String(), configured) || (method == "GET" && strings.Contains(w.Body.String(), "Atlas") != (want == 200)) {
			t.Fatal("unexpected exposure of configured client details")
		}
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

func TestPairedDestinations(t *testing.T) {
	p, _ := newPairs(nil, "", nil)
	now := time.Now()
	rows, _ := p.change(t.Context(), pairInput{Action: "request", Name: "lab", Digest: pairDigest(strings.Repeat("f", 64))}, now)
	b := &board{revision: "initial", history: &history{pairs: p}, keys: map[string]string{"desk": strings.Repeat("a", 32)}}
	list := func(actor string, rev string) (int, taskList) {
		key := strings.Repeat("a", 32)
		r := httptest.NewRequest("POST", "/tasks", strings.NewReader(`{"Action":"list","Revision":"`+rev+`"}`))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, r, actor, key)
		var result taskList
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, result
	}
	if code, _ := list("", "initial"); code != 204 {
		t.Fatal("pending machine exposed")
	}
	action := pairInput{Action: "approve", Name: "lab", ID: rows[0].ID}
	p.change(t.Context(), action, now)
	code, data := list("", "initial")
	if code != 200 || strings.Join(data.Clients, ",") != "desk,lab" || b.keys["lab"] != "" {
		t.Fatal("owner destinations", data)
	}
	if _, mcp := list("desk", ""); len(mcp.Clients) != 0 {
		t.Fatal("MCP scope changed")
	}
	if !validStages([]stageInput{{Number: 1, To: "lab", Description: "Build"}, {Number: 2, To: "desk", Description: "Review"}}, b.destinations()) {
		t.Fatal("paired workflow target")
	}
	action.Action = "revoke"
	p.change(t.Context(), action, now)
	if code, updated := list("", data.Revision); code != 200 || len(updated.Clients) != 1 {
		t.Fatal("stale list")
	}
}
