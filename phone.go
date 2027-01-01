package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type phoneGrant struct {
	digest [32]byte
	until  time.Time
}

// Keep one grant per signed-in dashboard. Replacing or deleting the login
// invalidates its unused code even when the phone contacts another replica.
func (a *accounts) grantPhone(ctx context.Context, parent [32]byte, code string) bool {
	g := phoneGrant{sha256.Sum256([]byte(code)), time.Now().Add(2 * time.Minute)}
	if a.db != nil {
		var hash []byte
		if code != "" {
			hash = g.digest[:]
		}
		res, err := a.db.ExecContext(ctx, "UPDATE synaxis_logins SET phone=$1,phone_until=now()+interval '2 minutes' WHERE digest=$2 AND expires>now()", hash, parent[:])
		if err != nil {
			return false
		}
		n, err := res.RowsAffected()
		return err == nil && n == 1
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.sessions[parent]) {
		return false
	}
	if a.phones == nil {
		a.phones = make(map[[32]byte]phoneGrant)
	}
	if code == "" {
		delete(a.phones, parent)
	} else {
		a.phones[parent] = g
	}
	return true
}

func (a *accounts) takePhone(ctx context.Context, code string) ([32]byte, bool) {
	hash := sha256.Sum256([]byte(code))
	var parent [32]byte
	if a.db != nil {
		var raw []byte
		err := a.db.QueryRowContext(ctx, "UPDATE synaxis_logins SET phone=NULL,phone_until=NULL WHERE phone=$1 AND phone_until>now() AND expires>now() RETURNING digest", hash[:]).Scan(&raw)
		return parentFromBytes(raw, err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for id, g := range a.phones {
		if !now.Before(g.until) || !now.Before(a.sessions[id]) {
			delete(a.phones, id)
			continue
		}
		if g.digest == hash {
			delete(a.phones, id)
			return id, true
		}
	}
	return parent, false
}
func parentFromBytes(raw []byte, err error) ([32]byte, bool) {
	if err != nil || len(raw) != 32 {
		return [32]byte{}, false
	}
	return [32]byte(raw), true
}

func (a *accounts) phone(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Origin") != "https://"+r.Host || r.Header.Get("X-Synaxis-Account") != "1" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(403)
		return
	}
	var in struct {
		Pair   string
		Code   string
		Cancel bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	ctx := r.Context()
	if r.URL.Path == "/auth/phone-code" {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || a.role(ctx, token) != "owner" {
			w.WriteHeader(403)
			return
		}
		code := ""
		if !in.Cancel {
			code = strings.ToUpper(rand.Text()[:16])
		}
		if !a.grantPhone(ctx, sha256.Sum256([]byte(token)), code) {
			w.WriteHeader(503)
			return
		}
		if !in.Cancel {
			a.recordAccess("phone-grant")
		}
		json.NewEncoder(w).Encode(map[string]string{"code": code})
		return
	}
	if !a.attempts.Allow() {
		w.WriteHeader(429)
		return
	}
	u, err := a.read(ctx)
	if err != nil || u == nil {
		w.WriteHeader(503)
		return
	}
	if u.Factor != nil && in.Code == "" {
		w.WriteHeader(428)
		return
	}
	pair := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(in.Pair))
	parent, ok := a.takePhone(ctx, pair)
	if !ok {
		w.WriteHeader(401)
		return
	}
	if u.Factor != nil {
		// Pairing cannot use recovery codes or change the owner password.
		if len(in.Code) != 6 {
			w.WriteHeader(401)
			return
		}
		if status := a.consumeFactor(ctx, u, in.Code, ""); status != 200 {
			w.WriteHeader(status)
			return
		}
	}
	token, err := a.issue(ctx, "")
	if err != nil {
		w.WriteHeader(503)
		return
	}
	if !a.sessionDigest(ctx, parent, false) {
		a.session(ctx, token, true)
		w.WriteHeader(401)
		return
	}
	a.recordAccess("phone-login")
	json.NewEncoder(w).Encode(map[string]string{"token": token, "role": "owner"})
}
