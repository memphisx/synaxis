package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccessHistory(t *testing.T) {
	dir := t.TempDir()
	a := newAccounts(nil, dir, "")
	b := newAccounts(nil, dir, "")
	h := a.routes(http.NotFoundHandler(), "")
	var tokens []string
	for _, path := range []string{"/auth/setup", "/auth/login"} {
		var session struct{ Token string }
		if err := json.Unmarshal(accountRequest(h, path, "", exampleAccount).Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, session.Token)
	}
	accountRequest(h, "/auth/login", "", strings.Replace(exampleAccount, "example", "sensitive", 1))
	call := func(method, token, confirm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/auth/access", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Synaxis-Account", "1")
		req.Header.Set("X-Synaxis-Confirm", confirm)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if call("GET", "", "").Code != 403 || call("POST", tokens[0], "").Code != 400 {
		t.Fatal("access controls")
	}
	w := call("GET", tokens[0], "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Sign-in rejected") || strings.Contains(w.Body.String(), "sensitive") || strings.Contains(w.Body.String(), tokens[0]) {
		t.Fatal("unexpected activity")
	}
	if call("POST", tokens[0], "revoke-all").Code != 204 {
		t.Fatal("revoke")
	}
	for _, token := range tokens {
		if a.session(t.Context(), token, false) {
			t.Fatal("session survived")
		}
	}
	events, err := b.accessHistory(t.Context(), "")
	if err != nil || len(events) != 4 || events[0].Event != "revoke-all" {
		t.Fatal(events, err)
	}
	rows := make([]accessEvent, accessHistoryLimit)
	for i := range rows {
		rows[i] = accessEvent{time.Now(), "viewer"}
	}
	if err = saveJSON(filepath.Join(dir, ".access.json"), rows); err != nil {
		t.Fatal(err)
	}
	a.recordAccess("owner")
	events, err = b.accessHistory(t.Context(), "")
	if err != nil || len(events) != accessHistoryLimit || events[0].Event != "owner" {
		t.Fatal("history capacity")
	}
}
