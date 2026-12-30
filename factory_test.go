package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkflowReviewGates(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"a": strings.Repeat("a", 32), "b": strings.Repeat("b", 32)}
	var b *board
	load := func() {
		var err error
		b, err = openBoard(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
	}
	load()
	send := func(actor string, q taskRequest, status int) string {
		t.Helper()
		body, _ := json.Marshal(q)
		r := httptest.NewRequest("POST", "/tasks", bytes.NewReader(body))
		key := keys[actor]
		if actor == "" {
			key = strings.Repeat("c", 32)
		}
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, r, actor, key)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", actor, q.Action, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	q := taskRequest{Action: "workflow", Description: "build", Stages: []stageInput{{1, "a", "design"}, {1, "b", "plan"}, {2, "a", "internal stage"}, {3, "b", "future stage"}}}
	send("a", q, 403)
	send("", q, 200)
	if strings.Contains(send("a", taskRequest{Action: "list"}, 200), "internal stage") {
		t.Fatal("blocked details leaked")
	}
	send("", taskRequest{Action: "approve", ID: b.tasks[2].ID}, 409)
	for i, client := range []string{"a", "b"} {
		id := b.tasks[i].ID
		send("", taskRequest{Action: "approve", ID: id, Description: "revised"}, 200)
		if b.tasks[i].Description != "revised" {
			t.Fatal("operator instructions missing")
		}
		send(client, taskRequest{Action: "claim", ID: id}, 200)
		send(client, taskRequest{Action: "complete", ID: id, Result: "done"}, 200)
		load()
		if i == 0 && b.tasks[2].Status != "blocked" {
			t.Fatal("parallel gate opened early")
		}
	}
	if b.tasks[2].Status != "pending" {
		t.Fatal(b.tasks)
	}
	send("a", taskRequest{Action: "claim", ID: b.tasks[2].ID}, 409)
	send("", taskRequest{Action: "reject", ID: b.tasks[2].ID}, 200)
	load()
	if b.tasks[3].Status != "rejected" || strings.Contains(send("b", taskRequest{Action: "list"}, 200), "future stage") {
		t.Fatal("downstream gate")
	}
	q.Stages[1].Number = 3
	send("", q, 409)
	if len(b.tasks) != 4 {
		t.Fatal("partial workflow saved")
	}
}
