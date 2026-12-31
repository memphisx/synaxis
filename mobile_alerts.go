package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// Each owner session has at most one background subscription. The phone
// stores only a random read capability that cannot authorize dashboard APIs.
func (a *accounts) mobileSubscription(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || r.Header.Get("X-Synaxis-Account") != "1" || a.role(r.Context(), token) != "owner" {
		w.WriteHeader(403)
		return
	}
	login := sha256.Sum256([]byte(token))
	raw := make([]byte, 32)
	rand.Read(raw)
	key := "mobile_" + base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(key))
	if a.db != nil {
		res, err := a.db.ExecContext(r.Context(), "UPDATE synaxis_logins SET mobile=$1 WHERE digest=$2 AND expires>now()", digest[:], login[:])
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			w.WriteHeader(401)
			return
		}
	} else {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.mobile == nil {
			a.mobile = map[[32]byte][32]byte{}
		}
		for id := range a.mobile {
			if !a.sessions[id].After(time.Now()) {
				delete(a.mobile, id)
			}
		}
		if !a.sessions[login].After(time.Now()) {
			w.WriteHeader(401)
			return
		}
		a.mobile[login] = digest
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"key": key, "since": time.Now().UnixMilli()})
}
func (a *accounts) mobileAllowed(ctx context.Context, key string) bool {
	if len(key) != 50 || !strings.HasPrefix(key, "mobile_") {
		return false
	}
	digest := sha256.Sum256([]byte(key))
	if a.db != nil {
		var ok bool
		return a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM synaxis_logins WHERE mobile=$1 AND expires>now())", digest[:]).Scan(&ok) == nil && ok
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, stored := range a.mobile {
		if digest == stored && a.sessions[id].After(time.Now()) {
			return true
		}
	}
	return false
}

func mobileEvents(rows map[string][]record) map[string]int64 {
	events := map[string]int64{}
	for _, group := range rows {
		for _, r := range group {
			if r.Ended == nil {
				continue
			}
			if r.Alert != "" {
				events["history"] = max(events["history"], r.Ended.UnixMilli())
			}
			if r.ProviderIssue != "" || r.Status != "exited" && r.Status != "running" && r.Status != "" {
				events["inbox"] = max(events["inbox"], r.Ended.UnixMilli())
			}
		}
	}
	return events
}
