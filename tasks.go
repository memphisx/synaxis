package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type task struct {
	ID, From, To, Description, Status, Result string
	Created, Updated                          time.Time
}
type taskRequest struct{ Action, ID, To, Description, Result, Revision string }
type taskList struct {
	Revision string
	Clients  []string
	Tasks    []task
}

type board struct {
	sync.Mutex
	revision string
	path     string
	keys     map[string]string
	tasks    []task
}

func openBoard(dir string, keys map[string]string) (*board, error) {
	b := &board{revision: rand.Text(), path: filepath.Join(dir, ".delegations.json"), keys: keys}
	data, err := os.ReadFile(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	return b, json.Unmarshal(data, &b.tasks)
}

func (b *board) register(mux *http.ServeMux, admin string) {
	mux.HandleFunc("POST /tasks", func(w http.ResponseWriter, r *http.Request) {
		b.handle(w, r, "", admin)
	})
	mux.HandleFunc("POST /tasks/{client}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("client")
		b.handle(w, r, name, b.keys[name])
	})
}

func (b *board) handle(w http.ResponseWriter, r *http.Request, actor, key string) {
	w.Header().Set("Cache-Control", "no-store")
	if !authorized(r, key) {
		w.WriteHeader(401)
		return
	}
	var q taskRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	b.Lock()
	defer b.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if q.Action == "list" {
		if actor == "" && q.Revision == b.revision {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		out := taskList{Clients: []string{}, Tasks: []task{}}
		if actor == "" {
			out.Revision = b.revision
		}
		for client := range b.keys {
			if client != actor {
				out.Clients = append(out.Clients, client)
			}
		}
		sort.Strings(out.Clients)
		for _, t := range b.tasks {
			if actor == "" || actor == t.From || (actor == t.To && t.Status != "pending" && t.Status != "rejected") {
				out.Tasks = append(out.Tasks, t)
			}
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	rows := slices.Clone(b.tasks)
	now := time.Now().UTC()
	var updated task
	if q.Action == "propose" {
		if b.keys[q.To] == "" || actor == q.To || len(q.Description) > 4096 || strings.TrimSpace(q.Description) == "" {
			w.WriteHeader(400)
			return
		}
		status := "pending"
		if actor == "" {
			status = "ready"
		}
		updated = task{ID: rand.Text(), From: actor, To: q.To, Description: q.Description, Status: status, Created: now, Updated: now}
		if len(rows) >= 250 {
			i := len(rows) - 1
			for i >= 0 && rows[i].Status != "completed" && rows[i].Status != "rejected" && rows[i].Status != "cancelled" {
				i--
			}
			if i < 0 {
				w.WriteHeader(409)
				return
			}
			rows = slices.Delete(rows, i, i+1)
		}
		rows = append([]task{updated}, rows...)
	} else {
		i := slices.IndexFunc(rows, func(t task) bool { return t.ID == q.ID })
		if i < 0 {
			w.WriteHeader(409)
			return
		}
		t := &rows[i]
		switch {
		case actor == "" && q.Action == "approve" && t.Status == "pending" && b.keys[t.To] != "":
			t.Status = "ready"
		case actor == "" && q.Action == "reject" && t.Status == "pending":
			t.Status = "rejected"
		case actor == "" && q.Action == "cancel" && (t.Status == "ready" || t.Status == "claimed"):
			t.Status = "cancelled"
		case actor == t.To && q.Action == "claim" && t.Status == "ready":
			t.Status = "claimed"
		case actor == t.To && q.Action == "complete" && t.Status == "claimed" && len(q.Result) <= 8192 && strings.TrimSpace(q.Result) != "":
			t.Status = "completed"
			t.Result = q.Result
		default:
			w.WriteHeader(409)
			return
		}
		t.Updated = now
		updated = *t
	}
	if err := saveJSON(b.path, rows); err != nil {
		w.WriteHeader(500)
		return
	}
	b.tasks = rows
	b.revision = rand.Text()
	json.NewEncoder(w).Encode(updated)
}
