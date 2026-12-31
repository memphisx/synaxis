package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const artifactLimit = 4 << 20
const artifactQuota = 16 << 20

type projectFile struct {
	ID, Name string
	Size     int
	Added    time.Time
	Data     []byte `json:",omitempty"`
}

func fileLabel(name string) bool {
	return utf8.ValidString(name) && name != "" && name != "." && name != ".." && len(name) <= 150 && strings.TrimSpace(name) == name &&
		!strings.ContainsAny(name, "/\\:") && strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) == -1
}

// Keep files out of task lists, agent prompts and the WebSocket stream.
// Serialize mutations per project in PostgreSQL and within the single file server.
func (a *accounts) projectFiles(internal string) http.HandlerFunc {
	var mu sync.Mutex
	slots := make(chan struct{}, 3)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !authorized(r, internal) && (!ok || a.role(r.Context(), token) != "owner") {
			w.WriteHeader(403)
			return
		}
		projectID, id := r.PathValue("project"), r.URL.Query().Get("id")
		if !valid.MatchString(projectID) || id != "" && !valid.MatchString(id) {
			w.WriteHeader(400)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(503)
			return
		}
		var add projectFile
		switch r.Method {
		case "POST":
			name, err := url.PathUnescape(r.Header.Get("X-Synaxis-Filename"))
			if err != nil || !fileLabel(name) || id != "" {
				w.WriteHeader(400)
				return
			}
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, artifactLimit))
			if err != nil || len(data) == 0 {
				w.WriteHeader(413)
				return
			}
			add = projectFile{ID: rand.Text(), Name: name, Size: len(data), Added: time.Now().UTC(), Data: data}
		case "DELETE":
			if id == "" {
				w.WriteHeader(400)
				return
			}
		case "GET":
		default:
			w.WriteHeader(405)
			return
		}
		files := []projectFile{}
		archived := false
		ctx := r.Context()
		dir := filepath.Dir(a.path)
		path := filepath.Join(dir, ".files-"+projectID+".json")
		var tx *sql.Tx
		var raw []byte
		var err error
		if a.db != nil {
			tx, err = a.db.BeginTx(ctx, nil)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			defer tx.Rollback()
			err = tx.QueryRowContext(ctx, "SELECT COALESCE((payload->>'Archived')::boolean,false) FROM synaxis_projects WHERE id=$1 FOR UPDATE", projectID).Scan(&archived)
			if errors.Is(err, sql.ErrNoRows) {
				w.WriteHeader(404)
				return
			}
			if err == nil {
				err = tx.QueryRowContext(ctx, "SELECT payload FROM synaxis_files WHERE project=$1", projectID).Scan(&raw)
				if errors.Is(err, sql.ErrNoRows) {
					err = nil
				}
			}
		} else {
			if r.Method != "GET" {
				mu.Lock()
				defer mu.Unlock()
			}
			var projects []project
			body, e := os.ReadFile(filepath.Join(dir, ".projects.json"))
			if errors.Is(e, os.ErrNotExist) {
				w.WriteHeader(404)
				return
			}
			if e != nil || json.Unmarshal(body, &projects) != nil {
				w.WriteHeader(503)
				return
			}
			i := slices.IndexFunc(projects, func(p project) bool { return p.ID == projectID })
			if i < 0 {
				w.WriteHeader(404)
				return
			}
			archived = projects[i].Archived
			raw, err = os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		}
		if err != nil || len(raw) > 0 && json.Unmarshal(raw, &files) != nil {
			w.WriteHeader(503)
			return
		}
		if archived && r.Method != "GET" {
			w.WriteHeader(409)
			return
		}
		i := slices.IndexFunc(files, func(f projectFile) bool { return f.ID == id })
		if id != "" && i < 0 {
			w.WriteHeader(404)
			return
		}
		if r.Method == "POST" {
			total := add.Size
			for _, f := range files {
				total += len(f.Data)
			}
			if len(files) >= 16 || total > artifactQuota {
				w.WriteHeader(409)
				return
			}
			files = append(files, add)
		} else if r.Method == "DELETE" {
			files = slices.Delete(files, i, i+1)
		}
		if r.Method != "GET" {
			if tx != nil {
				payload, e := json.Marshal(files)
				err = e
				if err == nil {
					_, err = tx.ExecContext(ctx, "INSERT INTO synaxis_files(project,payload) VALUES($1,$2) ON CONFLICT(project) DO UPDATE SET payload=excluded.payload", projectID, payload)
				}
			} else {
				err = saveJSON(path, files)
			}
		}
		if err == nil && tx != nil {
			err = tx.Commit()
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if r.Method == "GET" && id != "" {
			f := files[i]
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Write(f.Data)
			return
		}
		for i := range files {
			files[i].Data = nil
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	}
}
