package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProjectLifecycle(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"desk": strings.Repeat("x", 32)}
	b, err := openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	p, err := b.saveProject(project{Name: "Release", Goal: "Prepare", Instructions: "internal notes", Team: []projectRole{{Client: "desk", Role: "Reviewer", Tool: "Codex", Profile: "review"}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err = openBoard(dir, keys)
	if err != nil || len(b.projects) != 1 || b.projects[0].Team[0].Role != "Reviewer" {
		t.Fatal(b, err)
	}
	stages := []stageInput{{1, "desk", "build", nil, false}, {2, "desk", "review", nil, false}}
	if _, err := b.createWorkflow("check", stages, time.Now(), p.ID, "Reviewer", ""); err != nil || b.tasks[0].Workflow.ProjectID != p.ID {
		t.Fatal(err)
	}
	if b.tasks[0].Assignment == nil || b.tasks[0].Assignment.Profile != "review" {
		t.Fatal("missing role")
	}
	b.tasks[0].Status = "ready"
	for action, want := range map[string]int{"list": 200, "project": 403} {
		r := httptest.NewRequest("POST", "/tasks/desk", strings.NewReader(`{"Action":"`+action+`","Project":{}}`))
		r.Header.Set("Authorization", "Bearer "+keys["desk"])
		w := httptest.NewRecorder()
		b.handle(w, r, "desk", keys["desk"])
		if w.Code != want || strings.Contains(w.Body.String(), "internal notes") || strings.Contains(w.Body.String(), "Reviewer") {
			t.Fatal(w.Code, w.Body)
		}
	}
	p.Archived = true
	if _, err = b.saveProject(p); err != nil {
		t.Fatal(err)
	}
	if _, err = b.saveProject(p); err == nil {
		t.Fatal("stale project accepted")
	}
	if _, err = b.createWorkflow("check", stages, time.Now(), p.ID); err == nil {
		t.Fatal("archived project accepted")
	}
}

func TestProjectNotes(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"alpha": strings.Repeat("a", 24)}
	b, _ := openBoard(dir, keys)
	p, err := b.saveProject(project{Name: "Work", Goal: "Ship"})
	if err != nil {
		t.Fatal(err)
	}
	q := taskRequest{ProjectID: p.ID, Description: "Review", Result: "internal-only"}
	for v := range 6 {
		q.Version = v
		note, err := b.saveNote(q, time.Now())
		if err != nil || note.Version != v+1 {
			t.Fatal(note, err)
		}
	}
	if _, err = b.saveNote(q, time.Now()); err == nil {
		t.Fatal("stale version accepted")
	}
	b, err = openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	p = b.projects[0]
	if len(p.Notes) != 5 || p.Notes[4].Version != 2 {
		t.Fatal(p.Notes)
	}
	p.Notes = nil
	p, err = b.saveProject(p)
	if err != nil || len(p.Notes) != 5 {
		t.Fatal("metadata edit lost versions")
	}
	for _, action := range []string{"list", "note"} {
		r := httptest.NewRequest("POST", "/tasks/alpha", strings.NewReader(`{"Action":"`+action+`"}`))
		r.Header.Set("Authorization", "Bearer "+keys["alpha"])
		w := httptest.NewRecorder()
		b.handle(w, r, "alpha", keys["alpha"])
		if strings.Contains(w.Body.String(), "internal-only") || (action == "note" && w.Code != 403) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestProjectBudgetGate(t *testing.T) {
	key := strings.Repeat("x", 32)
	b, _ := openBoard(t.TempDir(), map[string]string{"a": key, "b": key})
	project := project{Name: "Pilot", Goal: "Review", EnforceBudget: true}
	if _, err := b.saveProject(project); err == nil {
		t.Fatal("enabled without target")
	}
	project.BudgetUSD = 1
	p, err := b.saveProject(project)
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.createWorkflow("pilot", []stageInput{{1, "a", "Implement", nil, false}, {2, "b", "Review", nil, false}}, time.Now(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	b.tasks[0].Status = "completed"
	b.tasks[0].SessionID = "current"
	b.tasks[0].Previous = []previousAttempt{{SessionID: "first"}, {SessionID: "current"}}
	b.tasks[1].Status = "pending"
	usd, estimate := 0.4, 0.6
	b.history = &history{rows: map[string][]record{"a": {{ID: "first", Usage: &runUsage{EstimatedUSD: &estimate}}, {ID: "current", Usage: &runUsage{USD: &usd, EstimatedUSD: &estimate}}}}}
	request := func(action, actor string, want int) {
		r := httptest.NewRequest("POST", "/tasks", strings.NewReader(`{"Action":"`+action+`","ID":"`+b.tasks[1].ID+`"}`))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, r, actor, key)
		if w.Code != want {
			t.Fatalf("%s got %d", action, w.Code)
		}
	}
	request("approve", "", 409)
	p.BudgetUSD = 1.1
	p, err = b.saveProject(p)
	if err != nil {
		t.Fatal(err)
	}
	request("approve", "", 200)
	usd = 0.5
	request("claim", "b", 409)
	c := Command{ID: "next", Node: "b", TaskID: b.tasks[1].ID}
	if b.reserve(&c) != errBudget || b.tasks[1].Status != "ready" {
		t.Fatal("reservation escaped budget")
	}
	p.EnforceBudget = false
	if _, err = b.saveProject(p); err != nil {
		t.Fatal(err)
	}
	request("claim", "b", 200)
}

func TestProjectBriefHistory(t *testing.T) {
	dir := t.TempDir()
	b, _ := openBoard(dir, nil)
	p, err := b.saveProject(project{Name: "Pilot", Goal: "Test", PriorBriefs: []projectBrief{{Goal: "forged"}}})
	if err != nil || len(p.PriorBriefs) != 0 {
		t.Fatal(err, p)
	}
	for i := 1; i <= 7; i++ {
		p.Instructions = strings.Repeat("x", i)
		p.PriorBriefs = nil
		p, err = b.saveProject(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	p.BudgetUSD = 5
	if _, err = b.saveProject(p); err != nil {
		t.Fatal(err)
	}
	b, err = openBoard(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	history := b.projects[0].PriorBriefs
	if len(history) != 5 || history[0].Instructions != "xxxxxx" || history[4].Instructions != "xx" {
		t.Fatal(history)
	}
}

func TestNoteProvenance(t *testing.T) {
	b, _ := openBoard(t.TempDir(), nil)
	p, err := b.saveProject(project{Name: "Pilot", Goal: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	b.tasks = []task{{ID: "source", To: "desk", Status: "completed", Result: "Reviewed", Workflow: &factoryStage{ProjectID: "elsewhere", Number: 1}, Handoff: &stageCommit{Head: strings.Repeat("a", 40)}}}
	q := taskRequest{ID: "source", ProjectID: p.ID, Description: "Review", Result: "Reviewed"}
	if _, err = b.saveNote(q, time.Now()); err == nil {
		t.Fatal("cross-project source")
	}
	b.tasks[0].Workflow.ProjectID = p.ID
	q.Result = "modified"
	if _, err = b.saveNote(q, time.Now()); err == nil {
		t.Fatal("misattributed text")
	}
	q.Result = "Reviewed"
	note, err := b.saveNote(q, time.Now())
	if err != nil || note.Source == nil || note.Source.Commit.Head != b.tasks[0].Handoff.Head {
		t.Fatal(err, note)
	}
}
