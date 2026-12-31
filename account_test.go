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
	checkScopedAccounts(t, handlers, login.Token)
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

func checkScopedAccounts(t *testing.T, handlers []http.Handler, owner string) {
	t.Helper()
	for _, role := range []string{"viewer", "reviewer"} {
		body := `{"Action":"add","Username":"guest","Role":"` + role + `","Password":"testing fixture only"}`
		result := accountRequest(handlers[0], "/auth/members", owner, body)
		var list []memberView
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &list) != nil || len(list) != 1 || strings.Contains(result.Body.String(), "Hash") {
			t.Fatal("membership creation", result.Code)
		}
		auth := accountRequest(handlers[1], "/auth/login", "", body)
		var person struct{ Token, Role string }
		if json.Unmarshal(auth.Body.Bytes(), &person) != nil || person.Role != role {
			t.Fatal("login", auth.Code)
		}
		call := func(path, data string, want int) {
			t.Helper()
			got := accountRequest(handlers[0], path, person.Token, data)
			if got.Code != want {
				t.Fatalf("%s %s got %d", role, path, got.Code)
			}
		}
		call("/tasks", `{"Action":"list"}`, 204)
		call("/auth/members", body, 403)
		call("/api", `{"Action":"start"}`, 403)
		call("/tasks", `{"Action":"approve","ID":"test","Description":"Changed"}`, 403)
		status := 403
		if role == "reviewer" {
			status = 204
		}
		call("/tasks", `{"Action":"approve","ID":"test"}`, status)
		removed := accountRequest(handlers[1], "/auth/members", owner, `{"Action":"remove","ID":"`+list[0].ID+`"}`)
		if removed.Code != 200 {
			t.Fatal("remove", removed.Code)
		}
		call("/tasks", `{"Action":"list"}`, 401)
	}
}

func TestScopedServiceKeys(t *testing.T) {
	a := newAccounts(nil, t.TempDir(), "")
	h := a.routes(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), strings.Repeat("i", 32))
	var auth struct{ Token string }
	if json.Unmarshal(accountRequest(h, "/auth/setup", "", exampleAccount).Body.Bytes(), &auth) != nil {
		t.Fatal("setup")
	}
	for _, scope := range []string{"board", "history"} {
		var keys []memberView
		res := accountRequest(h, "/auth/members", auth.Token, `{"Action":"issue","Username":"reports","Role":"`+scope+`","Days":1}`)
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &keys) != nil || len(keys) != 1 || keys[0].Key == "" {
			t.Fatal("key setup")
		}
		key := keys[0].Key
		if raw, err := os.ReadFile(a.path); err != nil || strings.Contains(string(raw), key) {
			t.Fatal("key persisted")
		}
		if a.role(t.Context(), key) != "" || a.serviceRole(t.Context(), key) != scope {
			t.Fatal("key scope")
		}
		r := httptest.NewRequest("GET", "/history", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == 204) != (scope == "history") {
			t.Fatal(w.Code)
		}
		if (accountRequest(h, "/tasks", key, `{"Action":"list"}`).Code == 204) != (scope == "board") {
			t.Fatal("list")
		}
		if accountRequest(h, "/tasks", key, `{"Action":"approve","ID":"test"}`).Code != 403 {
			t.Fatal("unexpected approval")
		}
		accountRequest(h, "/auth/members", auth.Token, `{"Action":"remove","ID":"`+keys[0].ID+`"}`)
		if a.serviceRole(t.Context(), key) != "" {
			t.Fatal("revocation")
		}
	}
}

func TestDiagnosticsOwnerOnly(t *testing.T) {
	const admin = "fixture-private-operator-secret"
	dir := t.TempDir()
	a := newAccounts(nil, dir, admin)
	h := a.routes(http.NotFoundHandler(), admin)
	for _, token := range []string{"", "not-allowed", admin} {
		req := httptest.NewRequest("GET", "/auth/diagnostics", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if token != admin {
			if w.Code != 403 {
				t.Fatal(w.Code)
			}
			continue
		}
		var fields map[string]any
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &fields) != nil || len(fields) != 6 || fields["HistoryLimit"] == nil || fields["Storage"] != "Local files" || strings.Contains(w.Body.String(), dir) || strings.Contains(w.Body.String(), admin) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
