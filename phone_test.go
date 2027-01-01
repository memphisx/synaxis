package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func phoneRequest(h http.Handler, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://desk.example/auth/phone-"+path, strings.NewReader(body))
	r.Header.Set("Origin", "https://desk.example")
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Synaxis-Account", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func testPhone(t *testing.T, a, b *accounts) {
	t.Helper()
	ctx := t.Context()
	parent, err := a.issue(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes(http.NotFoundHandler(), "")
	other := b.routes(http.NotFoundHandler(), "")
	if accountRequest(h, "/auth/phone-code", parent, "{}").Code != 403 || phoneRequest(h, "code", "bad", "{}").Code != 403 {
		t.Fatal("missing origin or owner accepted")
	}
	create := func() string {
		var data struct{ Code string }
		r := phoneRequest(h, "code", parent, "{}")
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &data) != nil || len(data.Code) != 16 || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(r.Code)
		}
		return `{"Pair":"` + data.Code + `"}`
	}
	old := create()
	current := create()
	if phoneRequest(other, "connect", "", old).Code != 401 {
		t.Fatal("previous code accepted")
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, handler := range []http.Handler{h, other} {
		go func() { results <- phoneRequest(handler, "connect", "", current) }()
	}
	success := 0
	for range 2 {
		r := <-results
		if r.Code == 401 {
			continue
		}
		var login struct{ Token string }
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &login) != nil || login.Token == parent || b.role(ctx, login.Token) != "owner" {
			t.Fatal(r.Code)
		}
		success++
	}
	if success != 1 {
		t.Fatal("expected one successful pairing", success)
	}
	cancelled := create()
	if phoneRequest(h, "code", parent, `{"cancel":true}`).Code != 200 || phoneRequest(other, "connect", "", cancelled).Code != 401 {
		t.Fatal("cancel")
	}
	revoked := create()
	a.session(ctx, parent, true)
	if phoneRequest(other, "connect", "", revoked).Code != 401 {
		t.Fatal("signed out")
	}
}
func TestPhone(t *testing.T) {
	a := newAccounts(nil, t.TempDir(), "")
	if accountRequest(a.routes(http.NotFoundHandler(), ""), "/auth/setup", "", exampleAccount).Code != 200 {
		t.Fatal("setup")
	}
	testPhone(t, a, a)
}
