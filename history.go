package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const historyLimit = 250

func configuredHistoryLimit() (int, error) {
	raw := os.Getenv("SYNAXIS_HISTORY_LIMIT")
	if raw == "" {
		return historyLimit, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 100 || n > 2000 {
		return 0, errors.New("SYNAXIS_HISTORY_LIMIT must be between 100 and 2000")
	}
	return n, nil
}

// Only lifecycle metadata and numeric usage crosses the storage boundary. Never serialize Report
// or Session directly: both can contain sensitive terminal data.
type record struct {
	Diagnostic                sessionDiagnostic     `json:",omitzero"`
	ChatSaved                 bool                  `json:",omitempty"`
	ProviderIssue             string                `json:",omitempty"`
	Permissions               *[]permissionDecision `json:",omitempty"`
	Label                     *sessionLabel         `json:",omitempty"`
	Model                     string                `json:",omitempty"`
	Usage                     *runUsage             `json:",omitempty"`
	WorkDir                   string                `json:",omitempty"`
	Activity                  *activity             `json:",omitempty"`
	Limits                    Limits
	Alert                     string          `json:",omitempty"`
	AlertLog                  *[]alertAttempt `json:",omitempty"`
	Attempts                  int             `json:",omitempty"`
	RetryAt                   *time.Time      `json:",omitempty"`
	ID, Tool, Profile, Status string
	FirstSeen                 time.Time
	Ended                     *time.Time `json:",omitempty"`
}

type history struct {
	rollout  *rollout
	sender   *alertSender
	metrics  map[string]metricHours
	pairs    *pairings
	outboxes map[string]outbox
	store    *clusterStore
	mu       sync.Mutex
	enabled  bool
	dir      string
	rows     map[string][]record
}

func openHistory(dir string, keys map[string]string) (*history, error) {
	h := &history{dir: dir, rows: make(map[string][]record)}
	if dir == "" {
		return h, nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := h.loadRollout(); err != nil {
		return nil, err
	}
	for name := range keys {
		if err := h.loadMetrics(name); err != nil {
			log.Printf("metrics for %s: %v", name, err)
		}
		if err := h.loadFileOutbox(name); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(h.path(name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var rows []record
		if err = json.Unmarshal(data, &rows); err != nil {
			return nil, fmt.Errorf("history for %s: %w", name, err)
		}
		h.rows[name] = rows
	}
	return h, nil
}

func (h *history) path(name string) string { return filepath.Join(h.dir, name+".json") }

func (h *history) save(name string, rows []record) error {
	if h.store != nil {
		return h.store.save("history/"+name, rows)
	}
	if h.dir == "" {
		return nil
	}
	return saveJSON(h.path(name), rows)
}
func saveJSON(path string, rows any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".history-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(rows)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// Called under the hub lock on lifecycle changes only. A missing session on a
// fresh report is interrupted. Silence alone cannot establish that it ended.
func (h *history) observe(name string, sessions []*Session, now time.Time) error {
	limit, err := configuredHistoryLimit()
	if err != nil {
		return err
	}
	old := h.rows[name]
	rows := make([]record, 0, len(old)+len(sessions))
	for _, s := range sessions {
		var previous record
		r := record{Diagnostic: s.Diagnostic.safe(), ChatSaved: s.ChatSaved, Usage: s.Usage, WorkDir: s.WorkDir, Limits: s.Limits, Alert: s.Alert, ID: s.ID, Tool: s.Tool, Profile: s.Profile, Status: s.Status, FirstSeen: now}
		if knownIssue(s.ProviderIssue) {
			r.ProviderIssue = s.ProviderIssue
		}
		if s.OneShot != nil && modelID.MatchString(s.OneShot.Model) {
			r.Model = s.OneShot.Model
		}
		for _, prev := range old {
			if prev.ID == s.ID {
				previous = prev
				r.ChatSaved = r.ChatSaved || prev.ChatSaved
				r.AlertLog = prev.AlertLog
				r.Alert, r.Attempts, r.RetryAt = prev.Alert, prev.Attempts, prev.RetryAt
				if reflect.DeepEqual(r.Usage, prev.Usage) {
					r.Usage = prev.Usage
				}
				r.Permissions = prev.Permissions
				r.Label = prev.Label
				r.Activity = prev.Activity
				r.FirstSeen = prev.FirstSeen
				r.Ended = prev.Ended
				break
			}
		}
		if d := s.LastPermission; d != nil {
			var entries []permissionDecision
			if r.Permissions != nil {
				entries = *r.Permissions
			}
			if len(entries) == 0 || entries[len(entries)-1] != *d {
				entries = append(slices.Clone(entries), *d)
				if len(entries) > 32 {
					entries = entries[len(entries)-32:]
				}
				r.Permissions = &entries
			}
		}
		if r.Status == "running" {
			r.Ended = nil
		} else if r.Ended == nil {
			r.Ended = &now
		}
		logTransition(name, previous, r)
		rows = append(rows, r)
	}
	slices.Reverse(rows)
	for _, r := range old {
		if slices.ContainsFunc(sessions, func(s *Session) bool { return s.ID == r.ID }) {
			continue
		}
		if r.Ended == nil {
			previous := r
			r.Status = "interrupted"
			logTransition(name, previous, r)
			r.Ended = &now
		}
		// Keep live reports and outstanding delivery work. Once an alert
		// finishes, it is subject to the same limit at the next transition.
		if len(rows) < limit || r.Alert == "watching" || r.Alert == "pending" {
			rows = append(rows, r)
		}
	}
	for i, r := range rows {
		if r.Alert == "watching" && r.Ended != nil {
			rows[i].Alert = "pending"
		}
	}
	if slices.Equal(old, rows) {
		return nil
	}
	if err := h.save(name, rows); err != nil {
		return err
	}
	h.rows[name] = rows
	return nil
}

func sameLifecycle(a, b []*Session) bool {
	return slices.EqualFunc(a, b, func(x, y *Session) bool {
		return x.Diagnostic == y.Diagnostic && x.ProviderIssue == y.ProviderIssue && reflect.DeepEqual(x.LastPermission, y.LastPermission) && reflect.DeepEqual(x.Usage, y.Usage) && x.Limits == y.Limits && x.ID == y.ID && x.Status == y.Status && x.Profile == y.Profile && x.Tool == y.Tool
	})
}

// Operator labels are stored independently of fields supplied by the client.
type sessionLabel struct {
	Group            string `json:",omitempty"`
	Title            string
	Tags             []string
	Pinned, Archived bool
	Revision         int
}

func (h *history) organize(client, id string, label sessionLabel) error {
	rows := slices.Clone(h.rows[client])
	i := slices.IndexFunc(rows, func(r record) bool { return r.ID == id })
	if i < 0 {
		return errors.New("unknown session")
	}
	r := &rows[i]
	revision := 0
	if r.Label != nil {
		revision = r.Label.Revision
	}
	if label.Revision != revision {
		return errors.New("session label changed")
	}
	label.Title = strings.TrimSpace(label.Title)
	label.Group = strings.TrimSpace(label.Group)
	if label.Group != "" && !valid.MatchString(label.Group) {
		return errors.New("invalid session group")
	}
	if len(label.Title) > 160 || strings.ContainsAny(label.Title, "\r\n\x00") || len(label.Tags) > 10 || label.Archived && (r.Ended == nil || label.Pinned) {
		return errors.New("invalid label")
	}
	for j, tag := range label.Tags {
		if !valid.MatchString(tag) || slices.Contains(label.Tags[:j], tag) {
			return errors.New("invalid tag")
		}
	}
	label.Revision++
	r.Label = &label
	if err := h.save(client, rows); err != nil {
		return err
	}
	h.rows[client] = rows
	return nil
}
