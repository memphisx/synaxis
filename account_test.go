package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func accountRequest(h http.Handler, path, secret, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("X-Synaxis-Account", "1")
	r.Header.Set("Content-Type", "application/json")
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const exampleAccount = `{"Username":"operator","Password":"example password only"}`

func checkFirstSetup(t *testing.T, a, b *accounts) {
	t.Helper()
	for _, s := range []*accounts{a, b} {
		if err := s.prepare(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	const internal = "test-internal-credential-123456"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, internal) {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(204)
	})
	handlers := []http.Handler{a.routes(next, internal), b.routes(next, internal)}
	results := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range handlers {
		wg.Go(func() { results[i] = accountRequest(handlers[i], "/auth/setup", "", exampleAccount) })
	}
	wg.Wait()
	if results[0].Code == 409 {
		results[0], results[1] = results[1], results[0]
	}
	if results[0].Code != 200 || results[1].Code != 409 {
		t.Fatal(results[0].Code, results[1].Code)
	}
	var login struct{ Token string }
	if json.Unmarshal(results[0].Body.Bytes(), &login) != nil || login.Token == "" {
		t.Fatal("missing login")
	}
	for _, h := range handlers {
		if accountRequest(h, "/api", login.Token, "").Code != 204 || accountRequest(h, "/tasks/desk", login.Token, "").Code != 401 {
			t.Fatal("operator token scope")
		}
	}
	if accountRequest(handlers[1], "/auth/logout", login.Token, "").Code != 204 || accountRequest(handlers[0], "/tasks", login.Token, "").Code != 401 {
		t.Fatal("logout failed")
	}
	if accountRequest(handlers[0], "/auth/setup", "", exampleAccount).Code != 409 {
		t.Fatal("repeat registration")
	}
}

func TestFileAccount(t *testing.T) {
	dir := t.TempDir()
	a := newAccounts(nil, dir, "")
	checkFirstSetup(t, a, a)
	data, err := os.ReadFile(a.path)
	if err != nil || strings.Contains(string(data), "example password") {
		t.Fatal("password persistence")
	}
	b := newAccounts(nil, dir, "")
	if err := b.prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	h := b.routes(http.NotFoundHandler(), "ignored")
	if accountRequest(h, "/auth/login", "", strings.Replace(exampleAccount, "example", "wrong", 1)).Code != 401 {
		t.Fatal("invalid password accepted")
	}
	if accountRequest(h, "/auth/login", "", exampleAccount).Code != 200 {
		t.Fatal("login after restart")
	}
}

func TestKeyProtectedUpgrade(t *testing.T) {
	dir := t.TempDir()
	const key = "legacy-test-key-1234567890"
	a := newAccounts(nil, dir, key)
	if err := a.prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := newAccounts(nil, dir, "").prepare(t.Context()); err == nil {
		t.Fatal("missing legacy key exposed setup")
	}
	h := a.routes(http.NotFoundHandler(), key)
	if accountRequest(h, "/auth/setup", "", exampleAccount).Code != 401 {
		t.Fatal("legacy registration without authorization")
	}
	if accountRequest(h, "/auth/setup", key, exampleAccount).Code != 200 {
		t.Fatal("legacy setup failed")
	}
	if err := newAccounts(nil, dir, "").prepare(t.Context()); err != nil {
		t.Fatal(err)
	}
}
