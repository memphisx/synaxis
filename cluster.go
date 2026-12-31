package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const stateTable = `CREATE TABLE IF NOT EXISTS synaxis_state(name text PRIMARY KEY,payload bytea NOT NULL)`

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

type replica struct {
	db      *sql.DB
	handler http.Handler
}

func (r *replica) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/livez":
		w.WriteHeader(http.StatusOK)
	case "/readyz":
		if r.db != nil {
			ctx, cancel := context.WithTimeout(req.Context(), time.Second)
			defer cancel()
			if r.db.PingContext(ctx) != nil {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "Database unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	default:
		r.handler.ServeHTTP(w, req)
	}
}

func mustSetting(name string) string {
	v, err := setting(name)
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// Import only Synaxis JSON files into an unused database before
// starting a server. The file store is never modified.
func importState(ctx context.Context, dir, url string) error {
	if url == "" {
		return fmt.Errorf("database URL is required")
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
	var initialized bool
	if err := tx.QueryRowContext(ctx, "SELECT to_regclass('synaxis_schema') IS NOT NULL").Scan(&initialized); err != nil {
		return err
	}
	if initialized {
		return fmt.Errorf("target database already initialized")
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
	err = walkState(dir, func(_, key string, raw []byte) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO synaxis_state(name,payload) VALUES($1,$2)", key, raw)
		return err
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

var metricFile = regexp.MustCompile(`^\.metrics-([a-zA-Z0-9_-]{1,48})-([01][0-9]|2[0-4])$`)

func walkState(dir string, visit func(string, string, []byte) error) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		if entry.Name() == ".incomplete" {
			return fmt.Errorf("incomplete state copy")
		}
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("expected a regular file for %s", entry.Name())
		}
		var value any
		var key string
		if match := metricFile.FindStringSubmatch(name); match != nil {
			key = "metrics/" + match[1] + "/" + match[2]
			value = &[]hostSample{}
		} else if owner, ok := strings.CutPrefix(name, ".outbox-"); ok && valid.MatchString(owner) {
			key = "outbox/" + owner
			value = &outbox{}
		} else if projectID, ok := strings.CutPrefix(name, ".files-"); ok && valid.MatchString(projectID) {
			key = "files/" + projectID
			value = &[]projectFile{}
		} else if name == ".pairings" {
			key = "pairings"
			value = &[]pair{}
		} else if name == ".access" {
			key = "access"
			value = &[]accessEvent{}
		} else if name == ".webpush" {
			key = "webpush"
			value = &pushState{}
		} else if name == ".operator" {
			key = "operator"
			value = &operatorAccount{}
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
		switch v := value.(type) {
		case *[]accessEvent:
			if !validAccessHistory(*v) {
				return fmt.Errorf("invalid access history")
			}
		case *pushState:
			if !v.valid() {
				return errPushState
			}
		case *operatorAccount:
			if !v.validRecord() {
				return fmt.Errorf("invalid operator account")
			}
		case *[]projectFile:
			size := 0
			seen := map[string]bool{}
			for _, f := range *v {
				size += len(f.Data)
				if !valid.MatchString(f.ID) || seen[f.ID] || !fileLabel(f.Name) || f.Size <= 0 || f.Size != len(f.Data) || f.Size > artifactLimit || size > artifactQuota || len(*v) > 16 {
					return fmt.Errorf("invalid project files in %s", entry.Name())
				}
				seen[f.ID] = true
			}
		}
		if err := visit(entry.Name(), key, raw); err != nil {
			return err
		}
		count++
	}
	if count == 0 {
		return fmt.Errorf("no Synaxis state files found")
	}
	return nil
}
func runImport(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := importState(ctx, dir, mustSetting("SYNAXIS_DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
	log.Print("Imported Synaxis state")
}
