package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistoryRestart(t *testing.T) {
	dir := t.TempDir()
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	keys := map[string]string{"desk": key}
	open := func() *history {
		h, err := openHistory(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := open()
	start := time.Now().UTC()
	session := &Session{ID: "one", WorkDir: "/project", Tool: "Codex", Profile: "work", Status: "running", Output: []byte("private transcript")}
	observe := func(at time.Time, s ...*Session) {
		if err := h.observe("desk", s, at); err != nil {
			t.Fatal(err)
		}
	}
	observe(start, session)
	file, err := os.ReadFile(h.path("desk"))
	if err != nil || strings.Contains(string(file), "Output") || strings.Contains(string(file), "private") {
		t.Fatal("unexpected history file", err)
	}
	h = open()
	observe(start.Add(time.Second), session)
	if r := h.rows["desk"][0]; r.WorkDir != "/project" || !r.FirstSeen.Equal(start) || r.Ended != nil {
		t.Fatal(r)
	}
	session.Status = "exited"
	input := int64(120)
	session.Usage = &runUsage{Input: &input}
	observe(start.Add(2*time.Second), session)
	session2 := &Session{ID: "two", Status: "running"}
	observe(start.Add(3*time.Second), session, session2)
	h = open()
	observe(start.Add(4 * time.Second))
	h = open()
	rows := h.rows["desk"]
	if len(rows) != 2 || rows[0].Status != "interrupted" || rows[1].Status != "exited" || !rows[1].Ended.Equal(start.Add(2*time.Second)) {
		t.Fatal(rows)
	}
	if rows[1].Usage == nil || rows[1].Usage.Input == nil || *rows[1].Usage.Input != input {
		t.Fatal("lost usage after restart")
	}
	file, err = os.ReadFile(h.path("desk"))
	if err != nil || strings.Contains(string(file), "private transcript") {
		t.Fatal("unexpected transcript", err)
	}
	handler := hubWithHistory(admin, keys, h)
	for token, want := range map[string]int{admin: 200, key: 401, "": 401} {
		r := httptest.NewRequest("GET", "/history", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code)
		}
		if want == 200 {
			var result map[string][]record
			if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result["desk"]) != 2 {
				t.Fatal(w.Body.String())
			}
		}
	}
}

func TestHistoryRetention(t *testing.T) {
	h, _ := openHistory("", nil)
	for i := 0; i < historyLimit+3; i++ {
		if err := h.observe("desk", []*Session{{ID: fmt.Sprint(i), Status: "exited"}}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if r := h.rows["desk"]; len(r) != historyLimit || r[len(r)-1].ID != "3" {
		t.Fatal("retention")
	}
}

func TestMalformedHistory(t *testing.T) {
	dir := t.TempDir()
	h, _ := openHistory(dir, nil)
	if err := os.WriteFile(h.path("lab"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openHistory(dir, map[string]string{"lab": "key"}); err == nil {
		t.Fatal("expected corrupt file to be preserved")
	}
}

func TestOrganizeHistory(t *testing.T) {
	keys := map[string]string{"desk": "test"}
	dir := t.TempDir()
	h, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{ID: "session", Status: "running"}
	if err = h.observe("desk", []*Session{s}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if h.organize("desk", "session", sessionLabel{Archived: true}) == nil {
		t.Fatal("archived running session")
	}
	if h.organize("desk", "session", sessionLabel{Group: "!"}) == nil {
		t.Fatal("invalid group")
	}
	label := sessionLabel{Group: "delivery", Title: "Review", Pinned: true, Tags: []string{"project"}}
	if err = h.organize("desk", "session", label); err != nil {
		t.Fatal(err)
	}
	if h.organize("desk", "session", label) == nil {
		t.Fatal("stale overwrite")
	}
	s.Status = "exited"
	if err = h.observe("desk", []*Session{s}, time.Now()); err != nil {
		t.Fatal(err)
	}
	h, err = openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	saved := h.rows["desk"][0].Label
	if saved == nil || saved.Title != "Review" || !saved.Pinned || saved.Revision != 1 {
		t.Fatal(saved)
	}
	if err = h.organize("desk", "session", sessionLabel{Archived: true, Revision: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestConfiguredHistoryPreservesOutstandingAlerts(t *testing.T) {
	for _, value := range []string{"99", "2001", "bad"} {
		t.Setenv("SYNAXIS_HISTORY_LIMIT", value)
		if _, err := configuredHistoryLimit(); err == nil {
			t.Fatal(value)
		}
	}
	t.Setenv("SYNAXIS_HISTORY_LIMIT", "100")
	h, _ := openHistory("", nil)
	now := time.Now()
	for i := 0; i < 102; i++ {
		h.rows["desk"] = append(h.rows["desk"], record{ID: fmt.Sprint(i), Ended: &now, Status: "exited"})
	}
	h.rows["desk"][101].Alert = "pending"
	if err := h.observe("desk", nil, now); err != nil {
		t.Fatal(err)
	}
	rows := h.rows["desk"]
	if len(rows) != 101 || rows[100].ID != "101" {
		t.Fatal("pending delivery lost")
	}
	rows[100].Alert = "sent"
	if err := h.observe("desk", nil, now); err != nil || len(h.rows["desk"]) != 100 {
		t.Fatal("retention not restored", err)
	}
}

func TestSessionDiagnosticRetention(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"desk": strings.Repeat("c", 24)}
	h, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	s := Session{ID: "abc", Tool: "Codex", Profile: "personal", Status: "running", Output: []byte("private prompt")}
	before := s
	s.ProviderIssue = "network"
	s.Diagnostic = sessionDiagnostic{"turn", "tls", 502}
	if sameLifecycle([]*Session{&before}, []*Session{&s}) {
		t.Fatal("ignored live issue")
	}
	if err := h.observe("desk", []*Session{&s}, time.Now()); err != nil {
		t.Fatal(err)
	}
	restored, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	r := restored.rows["desk"][0]
	if r.Diagnostic != s.Diagnostic || r.ProviderIssue != "network" {
		t.Fatal(r)
	}
	if data, _ := json.Marshal(r); strings.Contains(string(data), "private prompt") {
		t.Fatal("persisted prompt")
	}
	if (sessionDiagnostic{"turn", "secret", 1234}).safe() != (sessionDiagnostic{Stage: "turn"}) {
		t.Fatal("unvalidated fields")
	}
}
