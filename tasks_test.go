package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestTaskReview(t *testing.T) {
	dir := t.TempDir()
	admin := strings.Repeat("o", 24)
	keys := map[string]string{"alpha": strings.Repeat("a", 24), "beta": strings.Repeat("b", 24), "third": strings.Repeat("c", 24)}
	var mux *http.ServeMux
	load := func() {
		b, err := openBoard(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		mux = http.NewServeMux()
		b.register(mux, admin)
	}
	load()
	send := func(actor, key string, q taskRequest) *httptest.ResponseRecorder {
		path := "/tasks"
		if actor != "" {
			path += "/" + actor
		}
		data, _ := json.Marshal(q)
		req := httptest.NewRequest("POST", path, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	call := func(actor string, q taskRequest, want int) string {
		t.Helper()
		key := keys[actor]
		if actor == "" {
			key = admin
		}
		w := send(actor, key, q)
		if w.Code != want {
			t.Fatalf("%v %s: status %d", q, actor, w.Code)
		}
		return w.Body.String()
	}
	proposal := taskRequest{Action: "propose", To: "beta", Description: "review document"}
	if send("", keys["alpha"], proposal).Code != 401 || send("beta", keys["alpha"], proposal).Code != 401 {
		t.Fatal("key isolation")
	}
	var created task
	if err := json.Unmarshal([]byte(call("alpha", proposal, 200)), &created); err != nil {
		t.Fatal(err)
	}
	id := created.ID
	if created.Status != "pending" || id == "" {
		t.Fatal(created)
	}
	list := taskRequest{Action: "list"}
	if strings.Contains(call("beta", list, 200), id) {
		t.Fatal("unapproved task disclosed")
	}
	approve := taskRequest{Action: "approve", ID: id}
	message := taskRequest{Action: "message", ID: id, Description: "Review under way"}
	call("alpha", message, 409)
	call("alpha", approve, 409)
	call("beta", taskRequest{Action: "claim", ID: id}, 409)
	call("", approve, 200)
	load()
	if !strings.Contains(call("beta", list, 200), id) || strings.Contains(call("third", list, 200), id) {
		t.Fatal("wrong recipients")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 6 {
		wg.Go(func() {
			if send("beta", keys["beta"], taskRequest{Action: "claim", ID: id}).Code == 200 {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("non-exclusive claim", wins.Load())
	}
	call("third", message, 409)
	call("alpha", taskRequest{Action: "message", ID: id, Description: strings.Repeat("a", 2049)}, 400)
	call("beta", message, 200)
	call("alpha", taskRequest{Action: "message", ID: id, Description: "Check headings too"}, 200)
	call("", taskRequest{Action: "message", ID: id, Description: "Report when ready"}, 200)
	load()
	if strings.Contains(call("third", list, 200), message.Description) {
		t.Fatal("unrelated participant can see notes")
	}
	var updated taskList
	if err := json.Unmarshal([]byte(call("alpha", list, 200)), &updated); err != nil {
		t.Fatal(err)
	}
	notes := updated.Tasks[0].Messages
	if updated.Tasks[0].Status != "claimed" || len(notes) != 3 || notes[0].From != "beta" || notes[1].From != "alpha" || notes[2].From != "" || notes[2].At.IsZero() {
		t.Fatal(notes)
	}
	artifact := taskRequest{Action: "message", ID: id, Artifact: "notes", Description: "  private detail\n"}
	call("alpha", artifact, 400)
	call("third", artifact, 409)
	call("beta", artifact, 200)
	artifact.Artifact = "../bad"
	call("beta", artifact, 400)
	review := taskRequest{Action: "review", ID: id, To: "third", Description: "Check summary"}
	call("alpha", review, 409)
	var child task
	response := call("beta", review, 200)
	if json.Unmarshal([]byte(response), &child) != nil || child.SourceTask != id || child.Status != "pending" || child.RequestKind != "review" || call("beta", review, 200) != response {
		t.Fatal(response)
	}
	review.Action = "assist"
	call("beta", review, 409)
	load()
	if strings.Contains(call("third", list, 200), child.ID) {
		t.Fatal("peer saw unapproved brief")
	}
	call("", taskRequest{Action: "approve", ID: child.ID}, 200)
	visible := call("third", taskRequest{Action: "claim", ID: child.ID}, 200)
	if strings.Contains(visible, id) || strings.Contains(call("third", list, 200), "private detail") {
		t.Fatal("peer saw source context")
	}
	call("third", taskRequest{Action: "assist", ID: child.ID, To: "alpha", Description: "Nested"}, 409)
	finish := taskRequest{Action: "complete", ID: id, Result: "review finished"}
	call("alpha", finish, 409)
	call("beta", finish, 200)
	call("alpha", message, 409)
	call("beta", finish, 409)
	load()
	if !strings.Contains(call("alpha", list, 200), finish.Result) {
		t.Fatal("lost result")
	}
}

func TestTaskLaunchLifecycle(t *testing.T) {
	dir := t.TempDir()
	key, admin := strings.Repeat("k", 24), strings.Repeat("o", 24)
	keys := map[string]string{"lab": key}
	b, _ := openBoard(dir, keys)
	h, _ := openHistory("", keys)
	mux := http.NewServeMux()
	b.register(mux, admin)
	mux.Handle("/", hubWithBoard(admin, keys, h, b))
	post := func(path, token string, data any, want int) string {
		t.Helper()
		payload, _ := json.Marshal(data)
		req := httptest.NewRequest("POST", path, bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %v got %d: %s", path, data, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	rep := Report{Instance: "host", Node: Node{Tools: []string{"Codex", "Shell"}}}
	sync := func() string { return post("/sync/lab", key, rep, 200) }
	sync()
	var created task
	if err := json.Unmarshal([]byte(post("/tasks", admin, taskRequest{Action: "propose", To: "lab", Description: "review docs"}, 200)), &created); err != nil {
		t.Fatal(err)
	}
	c := Command{Action: "start", Node: "lab", Tool: "Codex", TaskID: created.ID, Profile: "default", Input: "override"}
	post("/api", admin, c, 409)
	rep.TaskTools = []string{"Codex", "Shell"}
	sync()
	c.Tool = "Shell"
	post("/api", admin, c, 409)
	c.Tool = "Codex"
	id := post("/api", admin, c, 200)
	post("/api", admin, c, 409)
	post("/tasks/lab", key, taskRequest{Action: "claim", ID: created.ID}, 409)
	var commands []Command
	if err := json.Unmarshal([]byte(sync()), &commands); err != nil || len(commands) != 1 || commands[0].Input != "review docs" {
		t.Fatal(commands, err)
	}
	if b.tasks[0].Status != "dispatched" {
		t.Fatal(b.tasks)
	}
	rep.Ack = commands[0].Seq
	rep.Sessions = []*Session{{ID: id, Status: "running"}}
	sync()
	if b.tasks[0].Status != "running" {
		t.Fatal(b.tasks)
	}
	rep.Sessions[0].Status = "exited"
	rep.Sessions[0].Output = []byte("private output")
	sync()
	if b.tasks[0].Status != "review" || b.tasks[0].Result != "" {
		t.Fatal(b.tasks)
	}
	post("/tasks/lab", key, taskRequest{Action: "complete", ID: created.ID, Result: "bypass"}, 409)
	post("/tasks", admin, taskRequest{Action: "publish", ID: created.ID, SessionID: "previous", Result: "stale summary"}, 409)
	post("/tasks", admin, taskRequest{Action: "publish", ID: created.ID, SessionID: id, Result: "approved summary"}, 200)
	restored, err := openBoard(dir, keys)
	if err != nil || restored.tasks[0].Result != "approved summary" {
		t.Fatal(restored, err)
	}
}

func TestLostDispatchCanBeReopened(t *testing.T) {
	keys := map[string]string{"desk": strings.Repeat("d", 24)}
	b, _ := openBoard(t.TempDir(), keys)
	b.tasks = []task{{ID: "work", To: "desk", Status: "dispatched", SessionID: "missing"}}
	if err := b.reconcile("desk", nil, nil); err != nil || b.tasks[0].Status != "interrupted" {
		t.Fatal(b.tasks, err)
	}
	admin := strings.Repeat("a", 24)
	req := httptest.NewRequest("POST", "/tasks", strings.NewReader(`{"Action":"reopen","ID":"work"}`))
	req.Header.Set("Authorization", "Bearer "+admin)
	w := httptest.NewRecorder()
	b.handle(w, req, "", admin)
	if w.Code != 200 || b.tasks[0].Status != "ready" || b.tasks[0].SessionID != "" {
		t.Fatal(b.tasks, w.Code)
	}
}

func TestOperatorQuestion(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"alpha": strings.Repeat("a", 24), "beta": strings.Repeat("b", 24)}
	b, err := openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	call := func(actor string, q taskRequest, status int) string {
		t.Helper()
		key := keys[actor]
		if actor == "" {
			key = strings.Repeat("o", 24)
		}
		payload, _ := json.Marshal(q)
		r := httptest.NewRequest("POST", "/tasks", bytes.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, r, actor, key)
		if w.Code != status {
			t.Fatalf("got %d for %s", w.Code, q.Action)
		}
		return w.Body.String()
	}
	q := taskRequest{Action: "ask", Description: "Which build?"}
	var item task
	if err := json.Unmarshal([]byte(call("alpha", q, 200)), &item); err != nil {
		t.Fatal(err)
	}
	if item.Status != "question" || !strings.Contains(call("alpha", q, 200), item.ID) || len(b.tasks) != 1 {
		t.Fatal("duplicate question")
	}
	reply := taskRequest{Action: "answer", ID: item.ID, Result: "Build 123"}
	call("alpha", reply, 409)
	call("beta", reply, 409)
	call("", reply, 200)
	call("", reply, 409)
	b, err = openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	list := taskRequest{Action: "list"}
	if strings.Contains(call("beta", list, 200), item.ID) || !strings.Contains(call("alpha", list, 200), reply.Result) {
		t.Fatal("unexpected answer visibility")
	}
	if len(b.tasks[0].Decisions) != 1 || b.tasks[0].Decisions[0].Action != "answer" {
		t.Fatal("decision not persisted")
	}
	q.Choices = []string{"A", "A"}
	call("alpha", q, 400)
	q.Choices = []string{"A", "B"}
	var choice task
	if err := json.Unmarshal([]byte(call("alpha", q, 200)), &choice); err != nil {
		t.Fatal(err)
	}
	q.Choices = []string{"A", "C"}
	if strings.Contains(call("alpha", q, 200), choice.ID) {
		t.Fatal("different choices merged")
	}
	call("", taskRequest{Action: "answer", ID: choice.ID, Result: "C"}, 409)
	call("", taskRequest{Action: "answer", ID: choice.ID, Result: "B"}, 200)
	q.Choices = nil
	q.Description = "Another decision"
	json.Unmarshal([]byte(call("alpha", q, 200)), &item)
	call("", taskRequest{Action: "reject", ID: item.ID}, 200)
	reply.ID = item.ID
	call("", reply, 409)
}

func TestWorkflowRetryHistory(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("k", 24)
	keys := map[string]string{"desk": key}
	b, _ := openBoard(dir, keys)
	b.tasks = []task{{ID: "work", To: "desk", Status: "failed", SessionID: "run", Workflow: &factoryStage{ID: "flow", Number: 1}, RunDir: "/private", BaseCommit: strings.Repeat("a", 40), Previous: make([]previousAttempt, attemptLimit)}}
	b.tasks[0].Previous[0].SessionID = "oldest"
	call := func(actor, action, id string, code int) string {
		t.Helper()
		data, _ := json.Marshal(taskRequest{ID: "work", Action: action, SessionID: id})
		req := httptest.NewRequest("POST", "/tasks", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, req, actor, key)
		if w.Code != code {
			t.Fatal(action, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("", "reopen", "stale", 409)
	call("", "reopen", "run", 200)
	call("", "reopen", "run", 409)
	var err error
	b, err = openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	r := b.tasks[0]
	if r.OlderAttempts != 1 || len(r.Previous) != attemptLimit || r.Previous[0].SessionID == "oldest" || r.SessionID != "" || r.RunDir != "" || r.BaseCommit != "" {
		t.Fatal(r)
	}
	last := r.Previous[attemptLimit-1]
	if last.Status != "failed" || last.Reopened.IsZero() || last.SessionID != "run" || last.RunDir != "/private" || last.BaseCommit == "" {
		t.Fatal(last)
	}
	if !strings.Contains(call("", "list", "", 200), "/private") {
		t.Fatal("missing operator history")
	}
	for _, action := range []string{"list", "claim"} {
		s := call("desk", action, "", 200)
		if strings.Contains(s, "Previous") || strings.Contains(s, "OlderAttempts") || strings.Contains(s, "/private") {
			t.Fatal(s)
		}
	}
}
