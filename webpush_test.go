package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	wp "github.com/SherClockHolmes/webpush-go"
)

func fixtureSubscription(t *testing.T, id string) wp.Subscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return wp.Subscription{Endpoint: "https://fcm.googleapis.com/fcm/send/" + id, Keys: wp.Keys{Auth: base64.RawURLEncoding.EncodeToString(salt), P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())}}
}

type pushTransport func(*http.Request) (*http.Response, error)

func (f pushTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPushRegistration(t *testing.T) {
	dir := t.TempDir()
	a := newAccounts(nil, dir, "")
	sender, err := defaultPush("https://example.org/contact", nil)
	if err != nil {
		t.Fatal(err)
	}
	a.push = sender.push
	if err = a.push.bind(t.Context(), nil, dir); err != nil {
		t.Fatal(err)
	}
	h := a.routes(http.NotFoundHandler(), "")
	var login struct{ Token string }
	if err = json.Unmarshal(accountRequest(h, "/auth/setup", "", exampleAccount).Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if accountRequest(h, "/auth/push", "", `{"Action":"status"}`).Code != 403 {
		t.Fatal("anonymous registration")
	}
	sub := fixtureSubscription(t, "device")
	call := func(action string, s wp.Subscription, expected int) int {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"Action": action, "Subscription": s, "Device": deviceRef(s)})
		resp := accountRequest(h, "/auth/push", login.Token, string(body))
		if resp.Code != expected || strings.Contains(resp.Body.String(), s.Endpoint) || strings.Contains(resp.Body.String(), "Private") {
			t.Fatalf("unexpected response %d", resp.Code)
		}
		var data struct{ Count int }
		if expected == 200 && json.Unmarshal(resp.Body.Bytes(), &data) != nil {
			t.Fatal("response")
		}
		return data.Count
	}
	for _, bad := range []string{"http://fcm.googleapis.com/test", "https://localhost/path", "https://fcm.googleapis.com.example.org/test", "https://fcm.googleapis.com:8080/test", "https://user@web.push.apple.com/test"} {
		invalid := sub
		invalid.Endpoint = bad
		call("enable", invalid, 400)
	}
	if call("enable", sub, 200) != 1 || call("enable", sub, 200) != 1 {
		t.Fatal("duplicate")
	}
	if err := copyState(dir, filepath.Join(t.TempDir(), "copy")); err != nil {
		t.Fatal(err)
	}
	var status = 503
	sender.client.Transport = pushTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != sub.Endpoint || r.Header.Get("Topic") != "synaxis-history" || r.Header.Get("Authorization") == "" {
			t.Error("missing headers")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})
	for _, tc := range []struct {
		code      int
		ok, retry bool
	}{{503, false, true}, {201, true, false}, {410, false, false}} {
		status = tc.code
		ok, retry := sender.send(context.Background(), "client", record{ID: "test"})
		if ok != tc.ok || retry != tc.retry {
			t.Fatal(status, ok, retry)
		}
	}
	state, err := a.push.state(t.Context(), nil)
	if err != nil || len(state.Receipts) != 3 || state.Receipts[0].Outcome != "Expired" || state.Receipts[1].Outcome != "Accepted" || state.Receipts[2].Outcome != "Temporarily unavailable" {
		t.Fatal("delivery history", err, state.Receipts)
	}
	if call("status", sub, 200) != 0 {
		t.Fatal("expired registration retained")
	}
	call("enable", sub, 200)
	if call("disable", sub, 200) != 0 {
		t.Fatal("disable")
	}
	call("enable", sub, 200)
	other := fixtureSubscription(t, "other")
	if call("enable", other, 200) != 2 || call("remove", other, 200) != 1 {
		t.Fatal("individual removal")
	}
	state, err = a.push.state(t.Context(), nil)
	if err != nil || len(state.Devices) != 1 || state.Devices[0] != sub {
		t.Fatal("wrong browser retained")
	}
	if call("forget", sub, 200) != 1 {
		t.Fatal("history removal changed registrations")
	}
	state, err = a.push.state(t.Context(), nil)
	if err != nil || len(state.Receipts) != 0 {
		t.Fatal("history retained")
	}
	if call("clear", sub, 200) != 0 {
		t.Fatal("clear")
	}
	state, err = a.push.state(t.Context(), nil)
	if err != nil || len(state.Receipts) != 0 {
		t.Fatal("history retained")
	}
}
