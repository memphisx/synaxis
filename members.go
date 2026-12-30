package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
)

type member struct {
	ID, Username, Role, Salt string
	Hash                     []byte
}
type memberView struct{ ID, Username, Role string }

// Scoped tokens include an immutable membership identifier. The entire token
// is hashed for session lookup. Recreating a name never revives an old session.
type reviewerContext struct{}

func (a *accounts) role(ctx context.Context, token string) string {
	role, _ := a.identity(ctx, token)
	return role
}
func (a *accounts) identity(ctx context.Context, token string) (string, string) {
	if !a.session(ctx, token, false) {
		return "", ""
	}
	id, _, scoped := strings.Cut(token, ".")
	if !scoped {
		return "owner", ""
	}
	u, err := a.read(ctx)
	if err != nil || u == nil {
		return "", ""
	}
	for _, m := range u.Members {
		if m.ID == id && (m.Role == "viewer" || m.Role == "reviewer") {
			return m.Role, m.Username
		}
	}
	return "", ""
}

// Rebuild the request from the allowed fields before invoking a privileged handler.
func restrictRequest(r *http.Request, role string) bool {
	if role == "owner" {
		return true
	}
	if role != "viewer" && role != "reviewer" {
		return false
	}
	if r.Method == "GET" {
		return r.URL.Path == "/history" || r.URL.Path == "/api"
	}
	if r.Method != "POST" || r.URL.Path != "/tasks" {
		return false
	}
	var q taskRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	if dec.Decode(&q) != nil {
		return false
	}
	safe := taskRequest{Action: q.Action}
	switch q.Action {
	case "list":
		safe.Revision = q.Revision
	case "approve", "reject":
		if role != "reviewer" || q.Description != "" || q.ID == "" {
			return false
		}
		safe.ID = q.ID
	default:
		return false
	}
	data, _ := json.Marshal(safe)
	r.Body = io.NopCloser(strings.NewReader(string(data)))
	r.ContentLength = int64(len(data))
	return true
}

func (a *accounts) manage(internal string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !authorized(r, internal) && a.role(r.Context(), token) != "owner" {
			w.WriteHeader(403)
			return
		}
		if r.Method != "GET" && (r.Method != "POST" || r.Header.Get("X-Synaxis-Account") != "1") {
			w.WriteHeader(403)
			return
		}
		var input struct{ Action, ID, Username, Role, Password string }
		if r.Method == "POST" {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
				w.WriteHeader(400)
				return
			}
		}
		a.editMu.Lock()
		defer a.editMu.Unlock()
		u, err := a.read(r.Context())
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if u == nil {
			w.WriteHeader(409)
			return
		}
		if r.Method == "POST" {
			before, _ := json.Marshal(u)
			switch input.Action {
			case "add":
				name := strings.TrimSpace(input.Username)
				if !valid.MatchString(name) || len(input.Password) > 1024 || len([]rune(strings.TrimSpace(input.Password))) < 12 || (input.Role != "viewer" && input.Role != "reviewer") {
					w.WriteHeader(400)
					return
				}
				if len(u.Members) >= 32 || strings.EqualFold(name, u.Username) || slices.ContainsFunc(u.Members, func(m member) bool { return strings.EqualFold(m.Username, name) }) {
					w.WriteHeader(409)
					return
				}
				fresh := operatorAccount{Salt: rand.Text(), Iterations: 600000}
				hash, err := fresh.derive(input.Password)
				if err != nil {
					w.WriteHeader(500)
					return
				}
				u.Members = append(u.Members, member{rand.Text(), name, input.Role, fresh.Salt, hash})
			case "remove":
				idx := slices.IndexFunc(u.Members, func(m member) bool { return m.ID == input.ID })
				if idx < 0 {
					w.WriteHeader(409)
					return
				}
				u.Members = slices.Delete(u.Members, idx, idx+1)
			default:
				w.WriteHeader(400)
				return
			}
			if a.db != nil {
				after, _ := json.Marshal(u)
				result, err := a.db.ExecContext(r.Context(), "UPDATE synaxis_operator SET account=$1 WHERE singleton AND account=$2", after, before)
				if err != nil {
					w.WriteHeader(503)
					return
				}
				n, err := result.RowsAffected()
				if err != nil || n != 1 {
					w.WriteHeader(409)
					return
				}
			} else if saveJSON(a.path, u) != nil {
				w.WriteHeader(503)
				return
			}
		}
		out := []memberView{}
		for _, m := range u.Members {
			out = append(out, memberView{m.ID, m.Username, m.Role})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}
