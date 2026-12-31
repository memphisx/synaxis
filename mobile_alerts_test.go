package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBackgroundChecks(t *testing.T) {
	a := newAccounts(nil, t.TempDir(), "")
	now := time.Now().UTC()
	h := hubWithHistory("test-admin-only-1234567890", nil, &history{rows: map[string][]record{"private": {{ID: "secret", Status: "exited", Alert: "sent", Ended: &now}, {Status: "exit status 1", Ended: &now}}}})
	testBackgroundScope(t, a, a, h, true)
}
func testBackgroundScope(t *testing.T, a, b *accounts, hub http.Handler, hasRows bool) {
	t.Helper()
	first, second := a.routes(hub, "test-admin-only-1234567890"), b.routes(hub, "test-admin-only-1234567890")
	token, err := a.issue(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	subscribe := func() string {
		resp := accountRequest(first, "/auth/mobile-alerts", token, "")
		var data struct {
			Key   string
			Since int64
		}
		if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &data) != nil || data.Since == 0 || len(data.Key) != 50 {
			t.Fatal("registration", resp.Code)
		}
		return data.Key
	}
	get := func(key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/mobile-alerts", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		second.ServeHTTP(w, r)
		return w
	}
	old, key := subscribe(), subscribe()
	if get(old).Code != 401 || get(token).Code != 401 || accountRequest(first, "/auth/mobile-alerts", key, "").Code != 403 || b.session(t.Context(), key, false) {
		t.Fatal("wrong scope")
	}
	w := get(key)
	var stamps map[string]int64
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &stamps) != nil || hasRows && (len(stamps) != 2 || stamps["inbox"] == 0 || stamps["history"] == 0) {
		t.Fatal("feed", w.Code)
	}
	a.session(t.Context(), token, true)
	if get(key).Code != 401 {
		t.Fatal("key survived sign-out")
	}
}
