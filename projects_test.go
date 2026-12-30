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
	stages := []stageInput{{1, "desk", "build"}, {2, "desk", "review"}}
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
