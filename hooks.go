package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

type workflowHook struct {
	Key    string
	Stages []stageInput
}
type boardRun func(context.Context, func(*board) error) error

var hookBusy = errors.New("workflow trigger unavailable")

func parseHooks(config string, used map[string]bool, clients map[string]string) (map[string]workflowHook, error) {
	if config == "" {
		return nil, nil
	}
	var hooks map[string]workflowHook
	dec := json.NewDecoder(strings.NewReader(config))
	dec.DisallowUnknownFields()
	invalid := errors.New("invalid SYNAXIS_WORKFLOW_HOOKS configuration")
	if dec.Decode(&hooks) != nil || dec.Decode(new(any)) != io.EOF || len(hooks) == 0 || len(hooks) > 32 {
		return nil, invalid
	}
	for name, h := range hooks {
		if !valid.MatchString(name) || len(h.Key) < 24 || strings.TrimSpace(h.Key) != h.Key || used[h.Key] || len(h.Stages) < 2 || len(h.Stages) > 12 {
			return nil, invalid
		}
		if !validStages(h.Stages, clients) {
			return nil, invalid
		}
		used[h.Key] = true
	}
	return hooks, nil
}

func withHooks(next http.Handler, hooks map[string]workflowHook, run boardRun) http.Handler {
	if len(hooks) == 0 {
		return next
	}
	mux := http.NewServeMux()
	mux.Handle("/", next)
	mux.HandleFunc("POST /hooks/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		hook := hooks[name]
		if !authorized(r, hook.Key) {
			w.WriteHeader(401)
			return
		}
		var request struct{ Event string }
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&request) != nil || dec.Decode(new(any)) != io.EOF || !valid.MatchString(request.Event) {
			w.WriteHeader(400)
			return
		}
		var id string
		err := run(r.Context(), func(b *board) error {
			b.Lock()
			defer b.Unlock()
			busy := false
			for _, t := range b.tasks {
				f := t.Workflow
				if f == nil || f.Hook != name {
					continue
				}
				if f.Event == request.Event {
					id = f.ID
					return nil
				}
				if !closedTask(t.Status) {
					busy = true
				}
			}
			if busy {
				return hookBusy
			}
			var err error
			id, err = b.createPlan("Webhook "+name, hook.Stages, time.Now().UTC(), "", name, request.Event, nil)
			if err != nil {
				return hookBusy
			}
			return nil
		})
		if errors.Is(err, hookBusy) {
			w.WriteHeader(409)
			return
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"ID": id})
	})
	return mux
}
