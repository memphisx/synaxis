package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only record server-defined event names. Never serialize a request,
// provider output, browser subscription, client key or operator token.
var accessEvents = map[string]string{
	"push-remove": "Web Push browser removed",
	"setup":       "Owner account created",
	"owner":       "Owner signed in",
	"phone-grant": "Owner created a phone code", "phone-login": "Phone paired",
	"viewer":       "Viewer signed in",
	"reviewer":     "Reviewer signed in",
	"oidc":         "Owner signed in through OpenID Connect",
	"denied":       "Sign-in rejected",
	"password":     "Owner password changed",
	"enable":       "Authenticator enabled",
	"disable":      "Authenticator disabled",
	"recovery":     "Recovery code used",
	"add":          "Operator added",
	"issue":        "Read-only API key issued",
	"remove":       "Operator or API key removed",
	"approve":      "Client pairing approved",
	"reject":       "Client pairing rejected",
	"revoke":       "Client pairing revoked",
	"push-enable":  "Web Push enabled",
	"push-disable": "Web Push disabled",
	"push-forget":  "Web Push delivery history cleared",
	"push-clear":   "Web Push registrations cleared",
	"revoke-all":   "All dashboard sessions revoked",
}

type accessEvent struct {
	At    time.Time
	Event string
}

const accessHistoryLimit = 256

func validAccessHistory(entries []accessEvent) bool {
	if len(entries) > accessHistoryLimit {
		return false
	}
	for _, e := range entries {
		if accessEvents[e.Event] == "" || e.At.IsZero() {
			return false
		}
	}
	return true
}
func (a *accounts) recordAccess(event string) {
	if a == nil || accessEvents[event] == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := a.accessHistory(ctx, event); err != nil {
		log.Print("Could not record dashboard access event")
	}
}
func (a *accounts) accessHistory(ctx context.Context, event string) ([]accessEvent, error) {
	a.auditMu.Lock()
	defer a.auditMu.Unlock()
	var entries []accessEvent
	var raw []byte
	var tx *sql.Tx
	var err error
	path := filepath.Join(filepath.Dir(a.path), ".access.json")
	if a.db != nil {
		tx, err = a.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		err = tx.QueryRowContext(ctx, "SELECT payload FROM synaxis_access WHERE singleton FOR UPDATE").Scan(&raw)
	} else {
		raw, err = os.ReadFile(path)
		if os.IsNotExist(err) {
			raw = []byte("[]")
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &entries) != nil || !validAccessHistory(entries) {
		return nil, errors.New("invalid access history")
	}
	if event == "" {
		return entries, nil
	}
	entries = append([]accessEvent{{time.Now().UTC(), event}}, entries...)
	if len(entries) > accessHistoryLimit {
		entries = entries[:accessHistoryLimit]
	}
	if tx == nil {
		return entries, saveJSON(path, entries)
	}
	raw, err = json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE synaxis_access SET payload=$1 WHERE singleton", raw); err != nil {
		return nil, err
	}
	return entries, tx.Commit()
}
func (a *accounts) accessLog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || a.role(ctx, token) != "owner" {
		w.WriteHeader(403)
		return
	}
	if r.Method == "POST" {
		if r.Header.Get("X-Synaxis-Account") != "1" || r.Header.Get("X-Synaxis-Confirm") != "revoke-all" {
			w.WriteHeader(400)
			return
		}
		if a.db != nil {
			if _, err := a.db.ExecContext(ctx, "DELETE FROM synaxis_logins"); err != nil {
				w.WriteHeader(503)
				return
			}
		} else {
			a.mu.Lock()
			clear(a.sessions)
			a.mu.Unlock()
		}
		a.recordAccess("revoke-all")
		w.WriteHeader(204)
		return
	}
	entries, err := a.accessHistory(ctx, "")
	if err != nil {
		w.WriteHeader(503)
		return
	}
	for i := range entries {
		entries[i].Event = accessEvents[entries[i].Event]
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}
