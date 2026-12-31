package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type pair struct {
	Name, ID, State string
	Created         time.Time
	Expires         time.Time `json:",omitzero"`
	Digest          string    `json:",omitempty"`
}
type pairings struct {
	mu       sync.RWMutex
	rows     []pair
	path     string
	db       *sql.DB
	static   map[string]string
	requests *rate.Limiter
}

func newPairs(db *sql.DB, dir string, keys map[string]string) (*pairings, error) {
	p := &pairings{db: db, static: keys, requests: rate.NewLimiter(rate.Every(time.Second), 32)}
	if db == nil && dir != "" {
		p.path = filepath.Join(dir, ".pairings.json")
		raw, err := os.ReadFile(p.path)
		if err == nil {
			err = json.Unmarshal(raw, &p.rows)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return p, nil
}
func pairDigest(key string) string {
	d := sha256.Sum256([]byte(key))
	return hex.EncodeToString(d[:])
}
func (p *pairings) names(keys map[string]string) map[string]string {
	if p == nil {
		return keys
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.rows) == 0 {
		return keys
	}
	out := maps.Clone(keys)
	if out == nil {
		out = map[string]string{}
	}
	for _, v := range p.rows {
		if v.State == "active" && out[v.Name] == "" {
			out[v.Name] = "paired"
		} // Too short for bearer authentication.
	}
	return out
}

type pairReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readPairs(ctx context.Context, q pairReader, lock bool) (*pairings, error) {
	stmt := "SELECT payload FROM synaxis_pairings WHERE singleton"
	if lock {
		stmt += " FOR UPDATE"
	}
	var raw []byte
	if err := q.QueryRowContext(ctx, stmt).Scan(&raw); err != nil {
		return nil, err
	}
	p := &pairings{}
	return p, json.Unmarshal(raw, &p.rows)
}
func (p *pairings) allows(r *http.Request, name string, keys map[string]string) bool {
	if keys[name] != "" {
		return authorized(r, keys[name])
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if p == nil || !ok || len(token) != 64 {
		return false
	}
	if p.db != nil {
		view, err := readPairs(r.Context(), p.db, false)
		return err == nil && view.allows(r, name, keys)
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, v := range p.rows {
		if v.Name == name && v.State == "active" {
			return subtle.ConstantTimeCompare([]byte(pairDigest(token)), []byte(v.Digest)) == 1
		}
	}
	return false
}

type pairInput struct{ Action, Name, ID, Digest string }

func (p *pairings) change(ctx context.Context, in pairInput, now time.Time) ([]pair, int) {
	var tx *sql.Tx
	var err error
	view := p
	if p.db != nil {
		tx, err = p.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, 503
		}
		defer tx.Rollback()
		view, err = readPairs(ctx, tx, in.Action != "" && in.Action != "poll")
		if err != nil {
			return nil, 503
		}
	} else {
		p.mu.Lock()
		defer p.mu.Unlock()
	}
	rows := slices.DeleteFunc(slices.Clone(view.rows), func(v pair) bool { return !v.Expires.IsZero() && !now.Before(v.Expires) })
	idx := slices.IndexFunc(rows, func(v pair) bool { return v.Name == in.Name })
	var result pair
	switch in.Action {
	case "":
		for i := range rows {
			rows[i].Digest = ""
		}
		return rows, 200
	case "request":
		raw, err := hex.DecodeString(in.Digest)
		if err != nil || len(raw) != 32 || !valid.MatchString(in.Name) {
			return nil, 400
		}
		if idx >= 0 || p.static[in.Name] != "" {
			return nil, 409
		}
		count := 0
		for _, v := range rows {
			if v.State == "pending" {
				count++
			}
		}
		if count >= 24 || len(rows) >= 2048 {
			return nil, 429
		}
		result = pair{Name: in.Name, ID: rand.Text(), State: "pending", Digest: hex.EncodeToString(raw), Created: now, Expires: now.Add(5 * time.Minute)}
		rows = append(rows, result)
	case "poll":
		if idx < 0 || rows[idx].ID != in.ID || rows[idx].Digest != in.Digest {
			return nil, 410
		}
		result = rows[idx]
		result.Digest = ""
		return []pair{result}, 200
	case "approve", "reject", "revoke":
		if idx < 0 || rows[idx].ID != in.ID {
			return nil, 409
		}
		result = rows[idx]
		if in.Action == "revoke" {
			if result.State != "active" {
				return nil, 409
			}
			// Never give another machine a revoked client's pending commands or history.
			result.State = "revoked"
			result.Digest = ""
		} else {
			if result.State != "pending" {
				return nil, 409
			}
			if in.Action == "approve" {
				result.State = "active"
				result.Expires = time.Time{}
			} else {
				result.State = "rejected"
				result.Expires = now.Add(15 * time.Second)
			}
		}
		rows[idx] = result
	default:
		return nil, 400
	}
	if tx != nil {
		raw, _ := json.Marshal(rows)
		if _, err = tx.ExecContext(ctx, "UPDATE synaxis_pairings SET payload=$1 WHERE singleton", raw); err != nil {
			return nil, 503
		}
		if err = tx.Commit(); err != nil {
			return nil, 503
		}
	} else {
		if p.path != "" && saveJSON(p.path, rows) != nil {
			return nil, 503
		}
		p.rows = rows
	}
	result.Digest = ""
	return []pair{result}, 200
}

func (p *pairings) routes(next http.Handler, a *accounts, admin string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", next)
	handle := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		public := r.URL.Path == "/pair"
		if !public {
			token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !authorized(r, admin) && a.role(r.Context(), token) != "owner" {
				w.WriteHeader(403)
				return
			}
		}
		var in pairInput
		if r.Method == "POST" {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			dec.DisallowUnknownFields()
			if r.Header.Get("Content-Type") != "application/json" || dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Action == "" || public != (in.Action == "request" || in.Action == "poll") {
				w.WriteHeader(400)
				return
			}
			if public && in.Action == "request" && !p.requests.Allow() {
				w.WriteHeader(429)
				return
			}
			if public && in.Action == "poll" && len(in.ID) < 20 {
				w.WriteHeader(400)
				return
			}
		} else if public || r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		rows, status := p.change(r.Context(), in, time.Now().UTC())
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		if !public && r.Method == "POST" {
			a.recordAccess(in.Action)
		}
		if !public && r.Method == "GET" {
			for name := range p.static {
				rows = append(rows, pair{Name: name, State: "configured"})
			}
		}
		if rows == nil {
			rows = []pair{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rows)
	}
	mux.HandleFunc("/pair", handle)
	mux.HandleFunc("/auth/pairings", handle)
	return mux
}

func (p *pairings) revoked(name string) bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return slices.ContainsFunc(p.rows, func(v pair) bool { return v.Name == name && v.State == "revoked" })
}
