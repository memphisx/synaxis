package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPasswordRotation(t *testing.T) {
	a := newAccounts(nil, t.TempDir(), "")
	h := a.routes(http.NotFoundHandler(), "")
	var login struct{ Token string }
	decode := func(body []byte) string {
		if err := json.Unmarshal(body, &login); err != nil || login.Token == "" {
			t.Fatal("no session", err)
		}
		return login.Token
	}
	first := decode(accountRequest(h, "/auth/setup", "", exampleAccount).Body.Bytes())
	second := decode(accountRequest(h, "/auth/login", "", exampleAccount).Body.Bytes())
	const change = `{"Current":"example password only","Next":"changed password only"}`
	for _, tc := range []struct {
		token, body string
		code        int
	}{
		{"", change, 403},
		{first, strings.Replace(change, "example", "invalid", 1), 403},
		{first, strings.Replace(change, "changed password only", "short", 1), 400},
		{first, change, 204},
		{second, change, 403},
	} {
		if got := accountRequest(h, "/auth/password", tc.token, tc.body).Code; got != tc.code {
			t.Fatalf("got %d wanted %d", got, tc.code)
		}
	}
	if a.session(t.Context(), first, false) || a.session(t.Context(), second, false) {
		t.Fatal("session survived")
	}
	if accountRequest(h, "/auth/login", "", exampleAccount).Code != 401 {
		t.Fatal("old password accepted")
	}
	if accountRequest(h, "/auth/login", "", strings.Replace(exampleAccount, "example", "changed", 1)).Code != 200 {
		t.Fatal("new password rejected")
	}
}
