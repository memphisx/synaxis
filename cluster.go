package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	_ "github.com/lib/pq"
)

const stateTable = `CREATE TABLE IF NOT EXISTS synaxis_state(name text PRIMARY KEY,payload bytea NOT NULL)`

// One dedicated PostgreSQL session owns both the advisory lock and every
// write. A lost connection must never be replaced under the existing hub.
type clusterStore struct {
	conn *sql.Conn
}

func setting(name string) (string, error) {
	url := os.Getenv(name)
	if file := os.Getenv(name + "_FILE"); file != "" {
		if url != "" {
			return "", fmt.Errorf("set only one source for %s", name)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		url = strings.TrimSpace(string(data))
		if url == "" {
			return "", fmt.Errorf("empty secret file for %s", name)
		}
	}
	return url, nil
}

func (s clusterStore) save(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = s.conn.ExecContext(ctx, `INSERT INTO synaxis_state (name,payload) VALUES ($1,$2)
 ON CONFLICT (name) DO UPDATE SET payload=excluded.payload`, key, raw)
	return err
}

func (s clusterStore) load(ctx context.Context, keys, mcp map[string]string) (*history, *board, error) {
	if _, err := s.conn.ExecContext(ctx, stateTable); err != nil {
		return nil, nil, err
	}
	h := &history{rows: map[string][]record{}, store: &s}
	b := &board{revision: rand.Text(), keys: mcp, store: &s}
	rows, err := s.conn.QueryContext(ctx, "SELECT name,payload FROM synaxis_state")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, nil, err
		}
		if name, ok := strings.CutPrefix(k, "outbox/"); ok && keys[name] != "" {
			if err := h.loadOutbox(name, raw); err != nil {
				return nil, nil, err
			}
		} else if k == "projects" {
			if err := json.Unmarshal(raw, &b.projects); err != nil {
				return nil, nil, err
			}
		} else if k == "tasks" {
			if err := json.Unmarshal(raw, &b.tasks); err != nil {
				return nil, nil, err
			}
		} else if name, ok := strings.CutPrefix(k, "history/"); ok && keys[name] != "" {
			var data []record
			if err := json.Unmarshal(raw, &data); err != nil {
				return nil, nil, err
			}
			h.rows[name] = data
		}
	}
	return h, b, rows.Err()
}

// Standbys answer liveness checks but never expose an independent console.
type replica struct {
	live   atomic.Bool
	leader atomic.Pointer[http.ServeMux]
}

func (r *replica) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	active := r.leader.Load()
	switch req.URL.Path {
	case "/livez":
		if r.live.Load() {
			w.WriteHeader(200)
			return
		}
	case "/readyz":
		if active != nil {
			w.WriteHeader(200)
			return
		}
	default:
		if active != nil {
			active.ServeHTTP(w, req)
			return
		}
	}
	w.Header().Set("Retry-After", "1")
	http.Error(w, "Control plane unavailable", http.StatusServiceUnavailable)
}

func (r *replica) elect(ctx context.Context, url string, activate func(context.Context, clusterStore) (*http.ServeMux, error)) error {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxIdleConns(0)
	deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
	conn, err := db.Conn(deadline)
	cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	defer func() { r.live.Store(false); r.leader.Store(nil) }()
	ticks := time.NewTicker(500 * time.Millisecond)
	defer ticks.Stop()
	for {
		probe, done := context.WithTimeout(ctx, 3*time.Second)
		if r.leader.Load() == nil {
			var won bool
			err = conn.QueryRowContext(probe, "SELECT pg_try_advisory_lock(1937337953, 1)").Scan(&won)
			if err == nil && won {
				var handler *http.ServeMux
				handler, err = activate(ctx, clusterStore{conn})
				if err == nil {
					r.leader.Store(handler)
					log.Print("Active control plane")
				}
			}
		} else {
			err = conn.PingContext(probe)
		}
		done()
		if err != nil {
			return fmt.Errorf("control plane database session lost: %w", err)
		}
		r.live.Store(true)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticks.C:
		}
	}
}

func mustSetting(name string) string {
	v, err := setting(name)
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// Import only Synaxis JSON files into an unused database with the same
// leadership lock as the live service. The file store is never modified.
func importState(ctx context.Context, dir, url string) error {
	if url == "" {
		return fmt.Errorf("database URL is required")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(1937337953, 1)").Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("stop all control planes before importing")
	}
	if _, err := tx.ExecContext(ctx, stateTable); err != nil {
		return err
	}
	var used bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT FROM synaxis_state)").Scan(&used); err != nil {
		return err
	}
	if used {
		return fmt.Errorf("target database already contains Synaxis state")
	}
	count := 0
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() {
			continue
		}
		var value any
		var key string
		if owner, ok := strings.CutPrefix(name, ".outbox-"); ok && valid.MatchString(owner) {
			key = "outbox/" + owner
			value = &outbox{}
		} else if name == ".projects" {
			key = "projects"
			value = &[]project{}
		} else if name == ".delegations" {
			key = "tasks"
			value = &[]task{}
		} else if valid.MatchString(name) {
			key = "history/" + name
			value = &[]record{}
		} else {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(value); err != nil || !json.Valid(raw) {
			return fmt.Errorf("unexpected data in %s", entry.Name())
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO synaxis_state(name,payload) VALUES($1,$2)", key, raw); err != nil {
			return err
		}
		count++
	}
	if count == 0 {
		return fmt.Errorf("no Synaxis state files found")
	}
	return tx.Commit()
}
func runImport(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := importState(ctx, dir, mustSetting("SYNAXIS_DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
	log.Print("Imported Synaxis state")
}
