package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// The configured issuer and immutable subject identify exactly one existing
// owner. Never grant access via an email claim or create accounts on callback.
type ownerSSO struct {
	issuer, clientID, secret, subject, origin string
	client                                    *http.Client
}

func (s *ownerSSO) validate() error {
	validURL := func(raw string, origin bool) bool {
		u, err := url.Parse(raw)
		return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "?#") && (!origin || u.Path == "")
	}
	if !validURL(s.issuer, false) || !validURL(s.origin, true) || s.clientID == "" || s.secret == "" || s.subject == "" {
		return errors.New("OIDC requires HTTPS issuer and origin, client ID, client secret and owner subject")
	}
	return nil
}
func loadOwnerSSO() (*ownerSSO, error) {
	s := &ownerSSO{issuer: mustSetting("SYNAXIS_OIDC_ISSUER"), clientID: mustSetting("SYNAXIS_OIDC_CLIENT_ID"), secret: mustSetting("SYNAXIS_OIDC_CLIENT_SECRET"), subject: mustSetting("SYNAXIS_OIDC_SUBJECT"), origin: mustSetting("SYNAXIS_OIDC_ORIGIN")}
	if s.issuer == "" && s.clientID == "" && s.secret == "" && s.subject == "" && s.origin == "" {
		return nil, nil
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	s.client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return s, nil
}

type loginFlow struct {
	State, Nonce, Verifier, Code string
	Until                        int64
}

const flowName = "__Host-synaxis-oidc"

func flowCookie(w http.ResponseWriter, f loginFlow, seconds int) {
	raw, _ := json.Marshal(f)
	http.SetCookie(w, &http.Cookie{Name: flowName, Value: base64.RawURLEncoding.EncodeToString(raw), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: seconds})
}
func readFlow(r *http.Request) (f loginFlow, ok bool) {
	cookie, err := r.Cookie(flowName)
	if err != nil {
		return
	}
	data, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || json.Unmarshal(data, &f) != nil || f.Until <= time.Now().Unix() || f.State == "" || f.Nonce == "" || f.Verifier == "" {
		return
	}
	return f, true
}
func (s *ownerSSO) config(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	p, err := oidc.NewProvider(ctx, s.issuer)
	if err != nil {
		return nil, nil, err
	}
	e := p.Endpoint()
	var meta struct {
		JWKS string `json:"jwks_uri"`
	}
	if p.Claims(&meta) != nil || !strings.HasPrefix(meta.JWKS, "https://") || !strings.HasPrefix(e.AuthURL, "https://") || !strings.HasPrefix(e.TokenURL, "https://") {
		return nil, nil, errors.New("invalid provider endpoints")
	}
	return p, &oauth2.Config{ClientID: s.clientID, ClientSecret: s.secret, Endpoint: e, RedirectURL: s.origin + "/auth/oidc/callback", Scopes: []string{oidc.ScopeOpenID}}, nil
}
func (a *accounts) oidcLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s := a.sso
	if s == nil || !strings.EqualFold("https://"+r.Host, s.origin) {
		w.WriteHeader(404)
		return
	}
	if r.URL.Path == "/auth/oidc/callback" {
		f, ok := readFlow(r)
		q := r.URL.Query()
		if !ok || f.Code != "" || q.Get("state") != f.State || q.Get("code") == "" || len(q.Get("code")) > 2048 || q.Has("error") || q.Has("iss") && q.Get("iss") != s.issuer {
			flowCookie(w, loginFlow{}, -1)
			http.Redirect(w, r, s.origin+"/?synaxis_return=failed", 303)
			return
		}
		f.Code = q.Get("code")
		flowCookie(w, f, 60)
		http.Redirect(w, r, s.origin+"/?synaxis_return=1", 303)
		return
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), s.client), 15*time.Second)
	defer cancel()
	u, err := a.read(ctx)
	if err != nil || u == nil || u.Factor != nil || a.legacy != "" {
		w.WriteHeader(403)
		return
	}
	if !a.attempts.Allow() {
		w.WriteHeader(429)
		return
	}
	if r.URL.Path == "/auth/oidc/start" {
		_, conf, err := s.config(ctx)
		if err != nil {
			http.Redirect(w, r, s.origin+"/?synaxis_return=failed", 303)
			return
		}
		f := loginFlow{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), Until: time.Now().Add(5 * time.Minute).Unix()}
		flowCookie(w, f, 300)
		http.Redirect(w, r, conf.AuthCodeURL(f.State, oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier)), 303)
		return
	}
	if r.Header.Get("X-Synaxis-Account") != "1" || r.Header.Get("Origin") != s.origin {
		w.WriteHeader(403)
		return
	}
	f, ok := readFlow(r)
	flowCookie(w, loginFlow{}, -1)
	if !ok || f.Code == "" {
		w.WriteHeader(403)
		return
	}
	provider, conf, err := s.config(ctx)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	tokens, err := conf.Exchange(ctx, f.Code, oauth2.VerifierOption(f.Verifier))
	if err != nil {
		w.WriteHeader(403)
		return
	}
	raw, _ := tokens.Extra("id_token").(string)
	id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: s.clientID}).Verify(ctx, raw)
	if err != nil || id.Nonce != f.Nonce || id.Subject != s.subject || len(id.Audience) != 1 {
		w.WriteHeader(403)
		return
	}
	token, err := a.issue(ctx, "")
	if err != nil {
		w.WriteHeader(503)
		return
	}
	current, err := a.read(ctx)
	if err != nil || current == nil || current.Salt != u.Salt || current.Factor != nil {
		a.session(ctx, token, true)
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	a.recordAccess("oidc")
	json.NewEncoder(w).Encode(map[string]string{"token": token, "role": "owner"})
}
