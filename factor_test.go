package main

import (
	"encoding/json"
	"github.com/pquerna/otp/totp"
	"net/http"
	"sync"
	"testing"
	"time"
)

func testOwnerFactor(t *testing.T, a, b *accounts) {
	t.Helper()
	now := time.Now().Truncate(30 * time.Second)
	a.factorClock = func() time.Time { return now }
	b.factorClock = a.factorClock
	h := []http.Handler{a.routes(http.NotFoundHandler(), ""), b.routes(http.NotFoundHandler(), "")}
	var login struct{ Token string }
	if err := json.Unmarshal(accountRequest(h[0], "/auth/login", "", exampleAccount).Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	var pending struct{ Secret, Recovery string }
	if err := json.Unmarshal(accountRequest(h[1], "/auth/enrollment", login.Token, "").Body.Bytes(), &pending); err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(pending.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"Current": "example password only", "Action": "enable", "Code": code, "Secret": pending.Secret, "Recovery": pending.Recovery})
	if got := accountRequest(h[0], "/auth/password", login.Token, string(body)).Code; got != 204 {
		t.Fatal("enrollment", got)
	}
	if b.session(t.Context(), login.Token, false) {
		t.Fatal("old session survived")
	}
	if got := accountRequest(h[1], "/auth/login", "", exampleAccount).Code; got != 428 {
		t.Fatal("factor skipped", got)
	}
	attempt := func(i int, code string) int {
		payload, _ := json.Marshal(map[string]string{"Username": "operator", "Password": "example password only", "Code": code})
		return accountRequest(h[i], "/auth/login", "", string(payload)).Code
	}
	if attempt(0, code) != 401 {
		t.Fatal("enrollment code reused")
	}
	now = now.Add(30 * time.Second)
	next, err := totp.GenerateCode(pending.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var codes [2]int
	for i := range 2 {
		wg.Go(func() { codes[i] = attempt(i, next) })
	}
	wg.Wait()
	if codes != [2]int{401, 200} && codes != [2]int{200, 401} {
		t.Fatal("concurrent code use", codes)
	}
	parent, err := a.issue(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var grant struct{ Code string }
	if err := json.Unmarshal(phoneRequest(h[0], "code", parent, "{}").Body.Bytes(), &grant); err != nil {
		t.Fatal(err)
	}
	pair := func(code string) int {
		body, _ := json.Marshal(map[string]string{"Pair": grant.Code, "Code": code})
		return phoneRequest(h[1], "connect", "", string(body)).Code
	}
	if pair("") != 428 {
		t.Fatal("missing pairing challenge")
	}
	now = now.Add(30 * time.Second)
	fresh, err := totp.GenerateCode(pending.Secret, now)
	if err != nil || pair(fresh) != 200 {
		t.Fatal("pairing with authenticator")
	}
	if got := attempt(1, pending.Recovery); got != 200 {
		t.Fatal("recovery", got)
	}
	u, err := a.read(t.Context())
	if err != nil || u == nil || u.Factor != nil {
		t.Fatal("recovery did not reset enrollment")
	}
}
func TestFileFactor(t *testing.T) {
	a := newAccounts(nil, t.TempDir(), "")
	if accountRequest(a.routes(http.NotFoundHandler(), ""), "/auth/setup", "", exampleAccount).Code != 200 {
		t.Fatal("setup")
	}
	testOwnerFactor(t, a, a)
}
