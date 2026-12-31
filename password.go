package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// Owners must be signed in and confirm the current password. A legacy
// administration key alone never grants access to password rotation.
func (a *accounts) changePassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ctx := r.Context()
	if !ok || r.Header.Get("X-Synaxis-Account") != "1" || a.role(ctx, token) != "owner" {
		w.WriteHeader(403)
		return
	}
	var input struct{ Current, Next, Action, Secret, Recovery, Code string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil || len(input.Current) > 1024 || len(input.Next) > 1024 || input.Action == "" && (len([]rune(strings.TrimSpace(input.Next))) < 12 || input.Next == input.Current) {
		w.WriteHeader(400)
		return
	}
	if !a.attempts.Allow() {
		w.WriteHeader(429)
		return
	}
	select {
	case a.hashing <- struct{}{}:
		defer func() { <-a.hashing }()
	default:
		w.WriteHeader(429)
		return
	}
	a.editMu.Lock()
	defer a.editMu.Unlock()
	u, err := a.read(ctx)
	if err != nil || u == nil {
		w.WriteHeader(503)
		return
	}
	hash, err := u.derive(input.Current)
	if err != nil || subtle.ConstantTimeCompare(hash, u.Hash) != 1 {
		w.WriteHeader(403)
		return
	}
	before, _ := json.Marshal(u)
	if u.Factor != nil && !u.Factor.accept(input.Code, time.Now()) {
		w.WriteHeader(403)
		return
	}
	switch input.Action {
	case "":
	case "enable":
		if a.legacy != "" || u.Factor != nil {
			w.WriteHeader(409)
			return
		}
		u.Factor = a.newFactor(input.Secret, input.Recovery, input.Code)
		if u.Factor == nil {
			w.WriteHeader(403)
			return
		}
		input.Next = input.Current
		u.Iterations = factorIterations
	case "disable":
		if u.Factor == nil {
			w.WriteHeader(409)
			return
		}
		u.Factor = nil
		u.Iterations = 600000
		input.Next = input.Current
	default:
		w.WriteHeader(400)
		return
	}
	u.Salt = rand.Text()
	u.Hash, err = u.derive(input.Next)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	status := a.replaceOwner(ctx, before, u)
	if status == 200 {
		if input.Action == "" {
			a.recordAccess("password")
		} else {
			a.recordAccess(input.Action)
		}
		status = 204
	}
	w.WriteHeader(status)
}
func (a *accounts) replaceOwner(ctx context.Context, before []byte, u *operatorAccount) int {
	if a.db != nil {
		tx, e := a.db.BeginTx(ctx, nil)
		if e != nil {
			return 503
		}
		defer tx.Rollback()
		after, _ := json.Marshal(u)
		res, e := tx.ExecContext(ctx, "UPDATE synaxis_operator SET account=$1 WHERE singleton AND account=$2", after, before)
		if e != nil {
			return 503
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return 409
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM synaxis_logins"); e != nil || tx.Commit() != nil {
			return 503
		}
	} else {
		a.mu.Lock()
		defer a.mu.Unlock()
		if saveJSON(a.path, u) != nil {
			return 503
		}
		clear(a.sessions)
	}
	return 200
}
