package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestOwnerSSO(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var callback atomic.Value
	var issuer string
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			out.Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			out.Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Use: "sig"}}})
		case "/token":
			q := callback.Load().(url.Values)
			if r.FormValue("code_verifier") == "" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != q.Get("code_challenge") {
				w.WriteHeader(400)
				return
			}
			claims := jwt.Claims{Issuer: issuer, Subject: r.FormValue("code"), Audience: jwt.Audience{"fixture"}, Expiry: jwt.NewNumericDate(time.Now().Add(time.Minute)), IssuedAt: jwt.NewNumericDate(time.Now())}
			raw, e := jwt.Signed(signer).Claims(claims).Claims(map[string]any{"nonce": q.Get("nonce")}).Serialize()
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
			out.Encode(map[string]string{"access_token": "fixture", "token_type": "Bearer", "id_token": raw})
		default:
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()
	issuer = mock.URL
	a := newAccounts(nil, t.TempDir(), "")
	const origin = "https://dashboard.example"
	a.sso = &ownerSSO{issuer: issuer, clientID: "fixture", secret: "test-only", subject: "owner-id", origin: origin, client: mock.Client()}
	if err = a.sso.validate(); err != nil {
		t.Fatal(err)
	}
	h := a.routes(http.NotFoundHandler(), "")
	perform := func(method, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Synaxis-Account", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if perform("GET", "/auth/oidc/start", nil).Code != 403 {
		t.Fatal("SSO before setup")
	}
	if accountRequest(h, "/auth/setup", "", exampleAccount).Code != 200 {
		t.Fatal("setup")
	}
	for _, subject := range []string{"other", "owner-id"} {
		start := perform("GET", "/auth/oidc/start", nil)
		if start.Code != 303 {
			t.Fatal(start.Code)
		}
		cookie := start.Result().Cookies()[0]
		if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" {
			t.Fatal("invalid flow cookie")
		}
		dest, _ := url.Parse(start.Header().Get("Location"))
		q := dest.Query()
		if q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" {
			t.Fatal("missing request binding")
		}
		callback.Store(q)
		bad := perform("GET", "/auth/oidc/callback?state=other&code=ignored", cookie)
		if bad.Header().Get("Location") != origin+"/?synaxis_return=failed" || bad.Result().Cookies()[0].MaxAge >= 0 {
			t.Fatal("unexpected callback state accepted")
		}
		cb := perform("GET", "/auth/oidc/callback?state="+q.Get("state")+"&code="+subject, cookie)
		if cb.Header().Get("Location") != origin+"/?synaxis_return=1" {
			t.Fatal("invalid return")
		}
		end := perform("POST", "/auth/oidc/finish", cb.Result().Cookies()[0])
		if subject == "other" {
			if end.Code != 403 {
				t.Fatal(end.Code)
			}
		} else {
			var result struct{ Token string }
			if end.Code != 200 || json.Unmarshal(end.Body.Bytes(), &result) != nil || a.role(t.Context(), result.Token) != "owner" {
				t.Fatal("owner login", end.Code)
			}
		}
	}
}
