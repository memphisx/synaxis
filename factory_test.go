package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	q := taskRequest{Action: "workflow", Description: "build", Stages: []stageInput{{1, "a", "design", nil, false}, {1, "b", "plan", nil, false}, {2, "a", "internal stage", nil, false}, {3, "b", "future stage", nil, false}}}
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
		if i == 0 {
			pause := taskRequest{Action: "pause-workflow", ID: b.tasks[i].Workflow.ID}
			send(client, pause, 403)
			send("", pause, 200)
			load()
			send(client, taskRequest{Action: "claim", ID: id}, 409)
			send("", taskRequest{Action: "approve", ID: b.tasks[1].ID}, 409)
			if err := b.reserve(&Command{Node: client, TaskID: id}); err == nil {
				t.Fatal("reserved paused task")
			}
			send("", taskRequest{Action: "resume-workflow", ID: pause.ID}, 200)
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

func TestCancelRemaining(t *testing.T) {
	stage := &factoryStage{ID: "one", Paused: true}
	rows := []task{{Workflow: stage, Status: "claimed"}, {Workflow: stage, Status: "pending"}, {Workflow: stage, Status: "ready"}, {Workflow: stage, Status: "blocked"}, {Status: "ready"}}
	if !controlWorkflow(rows, "one", "cancel-workflow", rows[0].Created) {
		t.Fatal("cancel failed")
	}
	for i, want := range []string{"claimed", "rejected", "cancelled", "rejected", "ready"} {
		if rows[i].Status != want || rows[i].held() {
			t.Fatalf("stage %d: %+v", i, rows[i])
		}
	}
	if !stage.Paused {
		t.Fatal("mutated uncommitted board")
	}
}

func TestStageHandoff(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"author": strings.Repeat("a", 32), "reviewer": strings.Repeat("b", 32)}
	b, err := openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	post := func(actor string, q taskRequest, code int) string {
		t.Helper()
		data, _ := json.Marshal(q)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/tasks", bytes.NewReader(data))
		key := keys[actor]
		if actor == "" {
			key = strings.Repeat("x", 32)
		}
		r.Header.Set("Authorization", "Bearer "+key)
		b.handle(w, r, actor, key)
		if w.Code != code {
			t.Fatalf("%s %d: %s", q.Action, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	post("", taskRequest{Action: "workflow", Description: "Feature", Stages: []stageInput{{1, "author", "Implement", nil, false}, {2, "reviewer", "Review", nil, false}}}, 200)
	first, second := b.tasks[0].ID, b.tasks[1].ID
	post("", taskRequest{Action: "approve", ID: first}, 200)
	run := Command{BaseCommit: strings.Repeat("b", 40), Node: "author", TaskID: first, WorkDir: "/private/work", ID: "session"}
	if err := b.reserve(&run); err != nil {
		t.Fatal(err)
	}
	g := &gitResult{SessionID: run.ID, Request: "inspect", Head: strings.Repeat("a", 40), Path: run.WorkDir, Repository: "/private/main", Branch: "synaxis/implementation"}
	p := &peer{Node: Node{Git: g, Sessions: []*Session{{ID: run.ID, WorkDir: run.WorkDir, Status: "exited"}}}}
	publish := Command{Node: "author", TaskID: first, ID: "session", RequestID: g.Request, Input: "Ready for review"}
	if b.publishStage(publish, p) == nil {
		t.Fatal("published before review")
	}
	if err := b.reconcile("author", p.Sessions, nil); err != nil {
		t.Fatal(err)
	}
	compare := Command{Node: "author", TaskID: first, Parent: run.ID, WorkDir: run.WorkDir}
	if got := b.reviewBase(compare); got == "" || got != run.BaseCommit {
		t.Fatal("starting commit missing", got)
	}
	compare.Parent = "unrelated"
	if b.reviewBase(compare) != "" {
		t.Fatal("wrong session allowed to compare")
	}
	compare.Parent = run.ID
	for _, modify := range []func(*gitResult){
		func(x *gitResult) { x.Status = " M file" }, func(x *gitResult) { x.Conflicts = "file" },
		func(x *gitResult) { x.SessionID = "replaced" }, func(x *gitResult) { x.Request = "stale" },
		func(x *gitResult) { x.Path = "/private/other" }, func(x *gitResult) { x.Head = "main" },
		func(x *gitResult) { x.Error = "unavailable" },
	} {
		invalid := *g
		modify(&invalid)
		p.Git = &invalid
		if b.publishStage(publish, p) == nil {
			t.Fatal("invalid snapshot accepted", invalid)
		}
	}
	p.Git = g
	if err := b.publishStage(publish, p); err != nil {
		t.Fatal(err)
	}
	if b.publishStage(publish, p) == nil {
		t.Fatal("published twice")
	}
	if b.reviewBase(compare) != "" {
		t.Fatal("stale review accepted")
	}
	b, err = openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if b.tasks[0].Handoff == nil || b.tasks[0].Handoff.Head != g.Head || b.tasks[1].Status != "pending" {
		t.Fatal(b.tasks)
	}
	visible := post("author", taskRequest{Action: "list"}, 200)
	if strings.Contains(visible, "/private") || strings.Contains(visible, g.Head) || !strings.Contains(visible, publish.Input) {
		t.Fatal("unexpected MCP data", visible)
	}
	pick := Command{Node: "reviewer", TaskID: second, SourceTask: first}
	if b.stageBase(pick) != "" {
		t.Fatal("used unapproved handoff")
	}
	post("", taskRequest{Action: "approve", ID: second}, 200)
	if b.stageBase(pick) != g.Head {
		t.Fatal("approved handoff missing")
	}
	pick.Node = "author"
	if b.stageBase(pick) != "" {
		t.Fatal("wrong destination accepted")
	}
	pick.Node = "reviewer"
	b.tasks[1].Workflow.Paused = true
	if b.stageBase(pick) != "" {
		t.Fatal("paused handoff")
	}
	b.tasks[1].Workflow.Paused = false
	original := b.tasks[1].Workflow.ID
	b.tasks[1].Workflow.ID = "another"
	if b.stageBase(pick) != "" {
		t.Fatal("cross workflow handoff")
	}
	b.tasks[1].Workflow.ID = original
	pick.ID = "review-session"
	pick.Action = "start"
	pick.Seq = 1
	pick.WorkDir = "/review"
	if err := b.reserve(&pick); err != nil || pick.BaseCommit != g.Head || b.tasks[1].BaseCommit != g.Head {
		t.Fatal("missing handoff guard", err)
	}
	h, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.stage("review-instance", pick); err != nil {
		t.Fatal(err)
	}
	h, err = openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	queue := h.restore("reviewer", Report{Instance: "review-instance"}).queue
	if len(queue) != 1 || queue[0].BaseCommit != g.Head {
		t.Fatal("revision check lost during command recovery")
	}
	if visible := post("reviewer", taskRequest{Action: "list"}, 200); strings.Contains(visible, g.Head) || strings.Contains(visible, "/review") {
		t.Fatal("operator checkout details exposed")
	}

}

func TestWorkflowDependencies(t *testing.T) {
	b, _ := openBoard(t.TempDir(), map[string]string{"a": "fixture"})
	now := time.Now()
	plan := []stageInput{{1, "a", "Design", nil, false}, {1, "a", "Docs", nil, false}, {2, "a", "Build", []int{1}, false}, {2, "a", "Publish docs", []int{2}, false}, {3, "a", "Test", []int{3}, false}, {4, "a", "Release", []int{4, 5}, false}}
	for _, bad := range [][]int{{0}, {1, 1}, {-1}, {3}, {4}, {7}} {
		plan[2].Needs = bad
		if _, err := b.createWorkflow("demo", plan, now, ""); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	plan[2].Needs = []int{1}
	if _, err := b.createWorkflow("demo", plan, now, ""); err != nil {
		t.Fatal(err)
	}
	finish := func(i int, status string) { b.tasks[i].Status = status; advanceWorkflow(b.tasks, b.tasks[i], now) }
	finish(0, "completed")
	if b.tasks[2].Status != "pending" || b.tasks[3].Status != "blocked" {
		t.Fatal("wrong branch released")
	}
	finish(1, "rejected")
	if b.tasks[3].Status != "rejected" || b.tasks[5].Status != "rejected" || b.tasks[4].Status != "blocked" {
		t.Fatal("wrong rejection propagation")
	}
	finish(2, "completed")
	if b.tasks[4].Status != "pending" {
		t.Fatal("independent task unavailable")
	}
}

func TestExtendWorkflow(t *testing.T) {
	b, _ := openBoard(t.TempDir(), map[string]string{"a": "test"})
	now := time.Now()
	id, err := b.createWorkflow("demo", []stageInput{{1, "a", "build", nil, false}, {1, "a", "review", nil, false}}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	q := taskRequest{ID: id, Version: 2, To: "a", Description: "Verify"}
	if err := b.extend(q, now); err != nil || b.tasks[2].Status != "blocked" {
		t.Fatal(err)
	}
	if b.extend(q, now) == nil {
		t.Fatal("duplicate")
	}
	for i := range 2 {
		b.tasks[i].Status = "completed"
		advanceWorkflow(b.tasks, b.tasks[i], now)
	}
	if b.tasks[2].Status != "pending" {
		t.Fatal("skipped approval")
	}
	q.Version++
	b.tasks[2].Status = "completed"
	if err := b.extend(q, now); err != nil || b.tasks[3].Status != "pending" {
		t.Fatal(err)
	}
	q.Version++
	b.tasks[3].Workflow.Paused = true
	if b.extend(q, now) == nil {
		t.Fatal("extended paused workflow")
	}
}

func TestConditionalHandoff(t *testing.T) {
	for _, published := range []bool{true, false} {
		rows := []task{
			{Status: "completed", Workflow: &factoryStage{Number: 1, Index: 1}},
			{Status: "blocked", Workflow: &factoryStage{Number: 2, Index: 2, RequireCommit: true}},
			{Status: "blocked", Workflow: &factoryStage{Number: 3, Index: 3}},
			{Status: "blocked", Workflow: &factoryStage{Number: 3, Index: 4, Needs: []int{1}}},
		}
		if published {
			rows[0].Handoff = &stageCommit{Head: "1234567890123456789012345678901234567890"}
		}
		advanceWorkflow(rows, rows[0], time.Now())
		if rows[3].Status != "pending" || published && (rows[1].Status != "pending" || rows[2].Status != "blocked") || !published && (rows[1].Status != "skipped" || rows[2].Status != "skipped") {
			t.Fatalf("%+v", rows)
		}
	}
}
