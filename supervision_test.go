package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSupervisionLifecycle(t *testing.T) {
	dir := t.TempDir()
	admin := strings.Repeat("o", 24)
	keys := map[string]string{"src": strings.Repeat("s", 24), "dst": strings.Repeat("d", 24)}
	mcp := map[string]string{"dst": strings.Repeat("m", 24)}
	var mux *http.ServeMux
	var b *board
	restart := func() {
		var err error
		b, err = openBoard(dir, mcp)
		if err != nil {
			t.Fatal(err)
		}
		h, err := openHistory(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		mux = http.NewServeMux()
		b.register(mux, admin)
		mux.Handle("/", hubWithBoard(admin, keys, h, b))
	}
	post := func(path, key string, data any, want int) string {
		t.Helper()
		buf, _ := json.Marshal(data)
		req := httptest.NewRequest("POST", path, bytes.NewReader(buf))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	sync := func(name string, r Report) []Command {
		var commands []Command
		if err := json.Unmarshal([]byte(post("/sync/"+name, keys[name], r, 200)), &commands); err != nil {
			t.Fatal(err)
		}
		return commands
	}
	restart()
	src := Report{Instance: "host", Node: Node{Sessions: []*Session{{ID: "session", Status: "running", Output: []byte("private transcript"), Profile: "private profile"}}}}
	dst := Report{Instance: "reviewer", Node: Node{TaskTools: []string{"Codex", "Shell"}, Tools: []string{"Codex", "Shell"}}}
	sync("src", src)
	sync("dst", dst)
	cmd := Command{Node: "src", ID: "session", Action: "supervise", Supervisor: &supervision{Destination: "dst", Tool: "Shell", Profile: "review", FailuresOnly: true, Notes: "Suggest next steps"}}
	post("/api", admin, cmd, 409)
	cmd.Supervisor.Tool = "Codex"
	post("/api", mcp["dst"], cmd, 401)
	post("/api", admin, cmd, 204)
	post("/api", admin, cmd, 409)
	restart()
	if len(sync("dst", dst)) != 0 || b.tasks[0].Status != "watching" {
		t.Fatal("silence triggered supervisor")
	}
	src.Sessions[0].Status = "private error text"
	sync("src", src)
	sync("src", src)
	if b.tasks[0].Status != "waiting" {
		t.Fatal(b.tasks)
	}
	restart()
	busy := dst
	for i := range 12 {
		busy.Sessions = append(busy.Sessions, &Session{ID: string(rune('a' + i)), Status: "running"})
	}
	if len(sync("dst", busy)) != 0 {
		t.Fatal("over capacity")
	}
	launches := sync("dst", dst)
	if len(launches) != 1 || launches[0].Tool != "Codex" || launches[0].Profile != "review" || strings.Contains(launches[0].Input, "private") || !strings.Contains(launches[0].Input, "Suggest next steps") {
		t.Fatal(launches)
	}
	replay := sync("dst", dst)
	if len(replay) != 1 || replay[0].ID != launches[0].ID || replay[0].Seq != launches[0].Seq {
		t.Fatal("duplicate dispatch")
	}
	dst.Ack = launches[0].Seq
	dst.Sessions = []*Session{{ID: launches[0].ID, Status: "exited"}}
	sync("dst", dst)
	if b.tasks[0].Status != "review" {
		t.Fatal(b.tasks)
	}
	post("/tasks", admin, taskRequest{Action: "publish", ID: b.tasks[0].ID, SessionID: launches[0].ID, Result: "private recommendation"}, 200)
	if strings.Contains(post("/tasks/dst", mcp["dst"], taskRequest{Action: "list"}, 200), "private") {
		t.Fatal("private review exposed")
	}
	restart()
	sync("src", src)
	if len(sync("dst", dst)) != 0 || b.tasks[0].Status != "completed" {
		t.Fatal("duplicate after restart")
	}
	row := b.tasks[0]
	if row.Trigger != "ended abnormally" || len(row.ReviewLog) != 5 {
		t.Fatal(row.Trigger, row.ReviewLog)
	}
	for i, status := range []string{"watching", "waiting", "dispatched", "review", "completed"} {
		if row.ReviewLog[i].Status != status || row.ReviewLog[i].Client != "dst" || row.ReviewLog[i].At.IsZero() {
			t.Fatal(row.ReviewLog)
		}
	}
}

func TestSupervisionTriggers(t *testing.T) {
	for _, tc := range []struct {
		status   string
		failures bool
		want     string
	}{
		{"running", true, "watching"}, {"exited", true, "skipped"}, {"exited", false, "waiting"}, {"", true, "waiting"}, {"CPU threshold exceeded", true, "waiting"},
	} {
		b, _ := openBoard(t.TempDir(), nil)
		b.tasks = []task{{Status: "watching", Supervisor: &supervision{Source: "lab", Session: "s", FailuresOnly: tc.failures}}}
		p := &peer{}
		if tc.status != "" {
			p.Sessions = []*Session{{ID: "s", Status: tc.status}}
		}
		if _, err := b.advance("lab", p, nil); err != nil || b.tasks[0].Status != tc.want {
			t.Fatal(tc, b.tasks, err)
		}
	}
}

func TestCancelWaitingSupervisor(t *testing.T) {
	admin := strings.Repeat("a", 24)
	keys := map[string]string{"reviewer": strings.Repeat("r", 24)}
	dir := t.TempDir()
	b, err := openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	b.tasks = []task{{ID: "one", To: "reviewer", Status: "waiting", Supervisor: &supervision{Tool: "Codex", Source: "source", Session: "s"}}}
	cancel := func(actor, key string) int {
		req := httptest.NewRequest("POST", "/tasks", strings.NewReader(`{"Action":"cancel","ID":"one"}`))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.handle(w, req, actor, key)
		return w.Code
	}
	if cancel("reviewer", keys["reviewer"]) != 409 || cancel("", admin) != 200 {
		t.Fatal("operator-only cancellation failed")
	}
	b, err = openBoard(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	p := &peer{Node: Node{Tools: []string{"Codex"}, TaskTools: []string{"Codex"}}}
	launches, err := b.advance("reviewer", p, nil)
	if err != nil || len(launches) > 0 || b.tasks[0].Status != "cancelled" {
		t.Fatal(launches, err)
	}
}

func TestRunningAttentionReview(t *testing.T) {
	now := time.Now()
	for _, quiet := range []bool{false, true} {
		b, _ := openBoard(t.TempDir(), map[string]string{"dst": "test"})
		watch := &supervision{Source: "src", Session: "s", Destination: "dst", Tool: "Codex", Profile: "work", OnQuiet: quiet, OnPermission: !quiet, TimeoutMinutes: 5}
		b.tasks = []task{{ID: "one", Status: "watching", To: "dst", Supervisor: watch}}
		o := &observation{last: now, quietSince: now.Add(-30 * time.Second), acknowledged: true}
		req := &permissionRequest{Expires: now.Add(-time.Minute), Input: "private args"}
		src := &peer{Node: Node{Seen: now, Sessions: []*Session{{ID: "s", Status: "running", Output: []byte("private output"), Permission: req}}}, observations: map[string]*observation{"s": o}}
		history := []record{{ID: "s", Activity: &activity{activitySettings: activitySettings{IdleSeconds: 30}}}}
		if _, err := b.advance("src", src, history); err != nil || b.tasks[0].Status != "watching" {
			t.Fatal("expired or acknowledged attention triggered")
		}
		req.Expires = now.Add(time.Minute)
		o.acknowledged = false
		if _, err := b.advance("src", src, history); err != nil || b.tasks[0].Status != "waiting" {
			t.Fatal("no review", err)
		}
		dst := &peer{Node: Node{Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, CanTimeRuns: true}}
		launches, err := b.advance("dst", dst, nil)
		if err != nil || len(launches) != 1 || launches[0].TimeoutMinutes != 5 || strings.Contains(launches[0].Input, "private") || strings.Contains(launches[0].Input, "terminal output for") != quiet {
			t.Fatal(launches, err)
		}
		src.Sessions[0].Status = "failed"
		b.advance("src", src, history)
		if again, err := b.advance("dst", dst, nil); err != nil || len(again) != 0 {
			t.Fatal("duplicate review")
		}
	}
}

func TestScheduleLaunch(t *testing.T) {
	dir := t.TempDir()
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	keys := map[string]string{"lab": key}
	b, _ := openBoard(dir, keys)
	post := func(actor string, request taskRequest, want int) string {
		t.Helper()
		body, _ := json.Marshal(request)
		r := httptest.NewRequest("POST", "/tasks", bytes.NewReader(body))
		token := admin
		if actor != "" {
			token = key
		}
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		b.handle(w, r, actor, token)
		if w.Code != want {
			t.Fatalf("%s: %d", request.Action, w.Code)
		}
		return w.Body.String()
	}
	when := time.Now().UTC().Add(time.Hour)
	spec := &scheduledRun{At: when, Tool: "Codex", Profile: "work", TimeoutMinutes: 20}
	req := taskRequest{Action: "schedule", To: "lab", Schedule: spec, Description: "scheduled review"}
	post("lab", req, 403)
	spec.Priority = 2
	post("", req, 400)
	spec.Priority = 0
	spec.MaxDelayMinutes = -1
	post("", req, 400)
	spec.MaxDelayMinutes = 0
	spec.At = when.Add(-2 * time.Hour)
	post("", req, 400)
	spec.At = when
	post("", req, 200)
	if strings.Contains(post("lab", taskRequest{Action: "list"}, 200), req.Description) {
		t.Fatal("disclosed to MCP")
	}
	b, _ = openBoard(dir, keys)
	p := &peer{Node: Node{Seen: when.Add(-time.Second), CanTimeRuns: true, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}}}
	advance := func(want int) []Command {
		t.Helper()
		commands, err := b.advance("lab", p, nil)
		if err != nil || len(commands) != want {
			t.Fatalf("got %v %v", commands, err)
		}
		return commands
	}
	advance(0)
	p.Seen = when
	p.Capacity = &launchPolicy{Limit: 1, Drain: true}
	advance(0)
	p.Capacity.Drain = false
	launch := advance(1)[0]
	if launch.Input != req.Description || launch.TimeoutMinutes != 20 || launch.Profile != "work" || launch.TaskID != b.tasks[0].ID {
		t.Fatal(launch)
	}
	b, _ = openBoard(dir, keys)
	advance(0)
	post("", req, 200)
	post("", taskRequest{Action: "cancel", ID: b.tasks[0].ID}, 200)
	advance(0)
	req.Action = "schedule-series"
	req.Runs = 3
	req.IntervalMinutes = 60
	spec.MaxDelayMinutes = 60
	post("", req, 400)
	spec.MaxDelayMinutes = 59
	post("", req, 200)
	b, _ = openBoard(dir, keys)
	if b.tasks[2].Occurrence != 3 || b.tasks[2].SeriesID == "" || !b.tasks[2].Schedule.At.Equal(when.Add(2*time.Hour)) {
		t.Fatal("series persistence")
	}
	advance(1)
	cancel := taskRequest{Action: "cancel-series", ID: b.tasks[1].ID}
	post("lab", cancel, 409)
	post("", cancel, 200)
	if b.tasks[0].Status != "dispatched" || b.tasks[1].Status != "cancelled" || b.tasks[2].Status != "cancelled" {
		t.Fatal("series cancellation")
	}
	p.Seen = when.Add(2 * time.Hour)
	advance(0)
}

func TestSchedulePriorityAndExpiry(t *testing.T) {
	b, _ := openBoard(t.TempDir(), map[string]string{"lab": "key"})
	now := time.Now().UTC()
	for i, priority := range []int{-1, 1, 0, 1, 1} {
		at := now.Add(-time.Duration(i) * time.Minute)
		spec := &scheduledRun{Tool: "Codex", Profile: "test", At: at, Priority: priority}
		if i == 4 {
			spec.MaxDelayMinutes = 1
		}
		b.tasks = append(b.tasks, task{To: "lab", Status: "waiting", Schedule: spec, ID: string(rune('a' + i))})
	}
	p := &peer{Node: Node{Seen: now, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Capacity: &launchPolicy{Limit: 2}}}
	out, err := b.advance("lab", p, nil)
	if err != nil || len(out) != 2 || out[0].TaskID != "d" || out[1].TaskID != "b" || b.tasks[4].Status != "skipped" || b.tasks[0].Status != "waiting" {
		t.Fatalf("%v %+v %+v", err, out, b.tasks)
	}
}

func TestScheduledResources(t *testing.T) {
	p := &peer{Node: Node{Seen: time.Now()}}
	s := scheduledRun{}
	if !s.resourcesReady(p) {
		t.Fatal("legacy client blocked")
	}
	s.MaxCPU = 60
	s.MinAvailableMiB = 500
	if s.resourcesReady(p) {
		t.Fatal("missing metrics")
	}
	cpu := 60.0
	p.Host = &hostUsage{CPU: &cpu, Sampled: p.Seen, Available: 500 << 20}
	if !s.resourcesReady(p) {
		t.Fatal("threshold")
	}
	p.Host.Available--
	if s.resourcesReady(p) {
		t.Fatal("insufficient RAM")
	}
	p.Host.Available++
	cpu++
	if s.resourcesReady(p) {
		t.Fatal("high CPU")
	}
	cpu--
	p.Host.Sampled = p.Seen.Add(-31 * time.Second)
	if s.resourcesReady(p) {
		t.Fatal("stale metrics")
	}
}

func TestIssueReview(t *testing.T) {
	for _, status := range []string{"running", "exited", "failed"} {
		b, _ := openBoard(t.TempDir(), map[string]string{"lab": "key"})
		w := &supervision{Source: "lab", Session: "s", OnProviderIssue: true, FailuresOnly: true}
		b.tasks = []task{{Status: "watching", Supervisor: w}}
		s := &Session{ID: "s", ProviderIssue: "untrusted details", Status: "running"}
		p := &peer{Node: Node{Sessions: []*Session{s}}}
		if w.attention(p, nil) != "" {
			t.Fatal("accepted raw error")
		}
		s.Status = status
		s.ProviderIssue = "rate"
		if _, err := b.advance("lab", p, nil); err != nil || b.tasks[0].Status != "waiting" || !strings.Contains(b.tasks[0].Description, "provider diagnostic: rate") {
			t.Fatal(err, b.tasks)
		}
	}
}

func TestReportingSchedule(t *testing.T) {
	b, _ := openBoard(t.TempDir(), map[string]string{"reporter": "key"})
	now := time.Now().UTC()
	b.tasks = []task{
		{ID: "schedule", Status: "waiting", To: "reporter", Description: "Focus on decisions", Schedule: &scheduledRun{At: now, ReportWorkflow: "flow", Tool: "Codex", Profile: "work"}},
		{ID: "task", To: "desk", Status: "completed", Updated: now, Workflow: &factoryStage{ID: "flow", Name: "private", Number: 1}, Description: "private", Result: "private", Handoff: &stageCommit{Head: strings.Repeat("b", 40), Branch: "private"}, Decisions: []decision{{Action: "approve", At: now, By: "private"}}},
		{ID: "missing", Status: "waiting", To: "reporter", Schedule: &scheduledRun{At: now, ReportWorkflow: "gone", Tool: "Codex", Profile: "work"}},
	}
	p := &peer{Node: Node{Seen: now, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}}}
	out, err := b.advance("reporter", p, nil)
	if err != nil || len(out) != 1 || b.tasks[2].Status != "skipped" {
		t.Fatal(err, out)
	}
	prompt := out[0].Input
	if strings.Contains(prompt, "private") || !strings.Contains(prompt, "status completed") || !strings.Contains(prompt, "last decision approve") || !strings.Contains(prompt, "commit bbbbbbbbbbbb") {
		t.Fatal(prompt)
	}
}

func TestScheduledRateRetry(t *testing.T) {
	b, _ := openBoard(t.TempDir(), map[string]string{"lab": "key"})
	now := time.Now().UTC()
	spec := &scheduledRun{Tool: "Codex", Profile: "work", At: now, MaxDelayMinutes: 30, RetryRateLimit: true}
	b.tasks = []task{{ID: "job", Status: "waiting", To: "lab", Schedule: spec, Description: "Inspect only"}}
	p := &peer{Node: Node{Seen: now, CanReportIssues: true, CanRunOnce: true, TaskTools: []string{"Codex"}, Tools: []string{"Codex"}}}
	for i := range 2 {
		out, err := b.advance("lab", p, nil)
		if err != nil || len(out) != 1 || out[0].OneShot == nil {
			t.Fatal(err, out)
		}
		if err := b.reconcile("lab", []*Session{{ID: out[0].ID, Status: "exit status 1", ProviderIssue: "rate"}}, nil); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if b.tasks[0].Status != "waiting" || b.tasks[0].Previous[0].SessionID != out[0].ID {
				t.Fatal(b.tasks)
			}
			if early, err := b.advance("lab", p, nil); err != nil || len(early) > 0 {
				t.Fatal("early retry")
			}
			p.Seen = b.tasks[0].RetryAfter
		}
	}
	if b.tasks[0].Status != "failed" || len(b.tasks[0].Previous) != 1 {
		t.Fatal(b.tasks)
	}
}

func TestFleetSpend(t *testing.T) {
	actual, estimate := 0.3, 0.7
	rows := []record{{Tool: "Codex", Profile: "Work", Usage: &runUsage{USD: &actual, EstimatedUSD: &estimate}}, {Tool: "Hermes", Profile: "work", Usage: &runUsage{EstimatedUSD: &estimate}}, {}}
	l := launchPolicy{Limit: 1, ProfileUSD: 0.4}
	if !l.valid() || l.spent(rows, "Codex", "work") || !l.spent(rows, "Hermes", "WORK") || l.spent(rows, "Hermes", "other") {
		t.Fatal("profile isolation")
	}
	l.HostUSD = 1
	if !l.spent(rows, "Codex", "other") {
		t.Fatal("host total")
	}
	l.HostUSD = -1
	if l.valid() {
		t.Fatal("negative budget")
	}
}

func TestSchedulePlacement(t *testing.T) {
	now := time.Now()
	b, _ := openBoard(t.TempDir(), map[string]string{"lab": "key", "backup": "key2", "outside": "key3"})
	spec := &scheduledRun{Tool: "Codex", Profile: "work", At: now, Candidates: []string{"lab", "backup"}}
	b.tasks = []task{{ID: "job", To: "lab", Status: "waiting", Schedule: spec, Description: "review"}}
	p := &peer{Node: Node{Seen: now, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Capacity: &launchPolicy{Limit: 1}}}
	check := func(name string, want int) {
		t.Helper()
		out, err := b.advance(name, p, nil)
		if err != nil || len(out) != want || want > 0 && out[0].Node != name {
			t.Fatal(name, out, err)
		}
	}
	check("lab", 0)
	p.Machine = &machineInfo{Profiles: map[string][]string{"Codex": {"work"}}}
	check("outside", 0)
	p.Capacity.Drain = true
	check("lab", 0)
	p.Capacity.Drain = false
	check("backup", 1)
	check("lab", 0)
	if b.tasks[0].To != "backup" {
		t.Fatal("destination not recorded")
	}
	b.tasks[0].Previous = []previousAttempt{{SessionID: b.tasks[0].SessionID}}
	b.tasks[0].Status = "waiting"
	check("lab", 0)
	check("backup", 1)
}

func TestStageRetry(t *testing.T) {
	for _, scenario := range []string{"rate", "interrupted", "cancel", "expired", "error"} {
		t.Run(scenario, func(t *testing.T) {
			b, _ := openBoard(t.TempDir(), map[string]string{"lab": "key"})
			b.tasks = []task{{ID: "work", Description: "Review", To: "lab", Status: "ready", Workflow: &factoryStage{ID: "flow", Number: 1}}}
			c := Command{TaskID: "work", Node: "lab", ID: "first", Tool: "Codex", Profile: "work", WorkDir: "/project", OneShot: &runOptions{Model: "example"}, RetryStage: true, TimeoutMinutes: 10}
			if err := b.reserve(&c); err != nil {
				t.Fatal(err)
			}
			session := &Session{ID: "first", Status: "exit status 1", ProviderIssue: "rate"}
			if scenario == "error" {
				session.ProviderIssue = "auth"
			}
			if scenario == "interrupted" {
				session.ID = "other"
			}
			if err := b.reconcile("lab", []*Session{session}, nil); err != nil {
				t.Fatal(err)
			}
			if scenario == "error" || scenario == "interrupted" {
				if b.tasks[0].StageRetry != nil || b.tasks[0].Status == "waiting" {
					t.Fatal("unsafe retry")
				}
				return
			}
			due := b.tasks[0].RetryAfter
			if due.IsZero() || b.tasks[0].Status != "waiting" {
				t.Fatal(b.tasks[0])
			}
			p := &peer{Node: Node{Name: "lab", Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, CanTimeRuns: true, CanRunOnce: true, CanReportIssues: true, CanSetWorkDir: true, Capacity: &launchPolicy{Limit: 1}, Machine: &machineInfo{Profiles: map[string][]string{"Codex": {"work"}}}}}
			run := func(at time.Time, n int) []Command {
				t.Helper()
				p.Seen = at
				out, err := b.advance("lab", p, nil)
				if err != nil || len(out) != n {
					t.Fatalf("got %d, want %d, err %v", len(out), n, err)
				}
				return out
			}
			run(due.Add(-time.Second), 0)
			controlWorkflow(b.tasks, "flow", "pause-workflow", due)
			run(due, 0)
			if scenario == "cancel" {
				controlWorkflow(b.tasks, "flow", "cancel-workflow", due)
				run(due, 0)
				return
			}
			controlWorkflow(b.tasks, "flow", "resume-workflow", due)
			if scenario == "expired" {
				run(due.Add(10*time.Minute), 0)
				if b.tasks[0].Status != "failed" {
					t.Fatal("window")
				}
				return
			}
			p.Capacity.Drain = true
			run(due, 0)
			p.Capacity.Drain = false
			retry := run(due, 1)[0]
			if retry.ID == c.ID || retry.Input != "Review" || retry.WorkDir != c.WorkDir || retry.OneShot.Model != "example" || retry.TimeoutMinutes != 10 || len(b.tasks[0].Previous) != 1 {
				t.Fatal(retry)
			}
			session.ID = retry.ID
			if err := b.reconcile("lab", []*Session{session}, nil); err != nil {
				t.Fatal(err)
			}
			if b.tasks[0].Status != "failed" {
				t.Fatal("unbounded retry")
			}
		})
	}
}

func TestBackupSupervisor(t *testing.T) {
	now := time.Now().UTC()
	b, err := openBoard(t.TempDir(), map[string]string{"primary": "a", "backup": "b", "source": "c"})
	if err != nil {
		t.Fatal(err)
	}
	makePeer := func() *peer {
		return &peer{Node: Node{Seen: now, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Machine: &machineInfo{Profiles: map[string][]string{"Codex": {"review"}}}}}
	}
	src, main, spare := makePeer(), makePeer(), makePeer()
	src.Sessions = []*Session{{ID: "s", Status: "running"}}
	peers := map[string]*peer{"primary": main, "backup": spare, "source": src}
	c := Command{Node: "source", ID: "s", Supervisor: &supervision{Tool: "Codex", Profile: "review", Destination: "primary", Backup: "source", BackupAfter: 5}}
	if b.supervise(src, c, peers) == nil {
		t.Fatal("source accepted as backup")
	}
	c.Supervisor.Backup = "backup"
	if err := b.supervise(src, c, peers); err != nil {
		t.Fatal(err)
	}
	src.Sessions[0].Status = "failed"
	advance := func(name string, want int) []Command {
		t.Helper()
		commands, err := b.advance(name, peers[name], nil)
		if err != nil || len(commands) != want {
			t.Fatal(name, commands, err)
		}
		return commands
	}
	advance("source", 0)
	advance("backup", 0)
	spare.Seen = b.tasks[0].Updated.Add(5 * time.Minute)
	spare.Machine.Profiles = nil
	advance("backup", 0)
	spare.Machine.Profiles = main.Machine.Profiles
	job := advance("backup", 1)[0]
	if job.Profile != "review" || job.Node != "backup" || b.tasks[0].To != "backup" {
		t.Fatal(job)
	}
	advance("primary", 0)
	advance("backup", 0)
	spare.Sessions = []*Session{{ID: job.ID, Status: "running"}}
	if err := b.supervise(spare, Command{Node: "backup", ID: job.ID, Supervisor: &supervision{Destination: "primary", Tool: "Codex", Profile: "review"}}, peers); err == nil {
		t.Fatal("supervisor chain accepted")
	}
}

func TestRetryReview(t *testing.T) {
	b, err := openBoard(t.TempDir(), map[string]string{"primary": "a", "backup": "b"})
	if err != nil {
		t.Fatal(err)
	}
	b.tasks = []task{{ID: "t", SessionID: "first", To: "backup", Status: "interrupted", Supervisor: &supervision{Destination: "primary", Backup: "backup", BackupAfter: 5, Tool: "Codex", Profile: "review"}}}
	attempt := func(actor, id string, want int) {
		t.Helper()
		data, _ := json.Marshal(taskRequest{Action: "retry-review", ID: "t", SessionID: id})
		req := httptest.NewRequest("POST", "/tasks", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer fixture-operator-test-only-12345")
		res := httptest.NewRecorder()
		b.handle(res, req, actor, "fixture-operator-test-only-12345")
		if res.Code != want {
			t.Fatal(res.Code, res.Body.String())
		}
	}
	attempt("", "first", 409)
	b.tasks[0].Status = "failed"
	attempt("backup", "first", 409)
	attempt("", "other", 409)
	attempt("", "first", 200)
	attempt("", "first", 409)
	p := &peer{Node: Node{Seen: time.Now(), Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Machine: &machineInfo{Profiles: map[string][]string{"Codex": {"review"}}}}}
	if jobs, err := b.advance("primary", p, nil); err != nil || len(jobs) != 0 {
		t.Fatal(jobs, err)
	}
	jobs, err := b.advance("backup", p, nil)
	if err != nil || len(jobs) != 1 || jobs[0].ID == "first" || b.tasks[0].Previous[0].SessionID != "first" {
		t.Fatal(jobs, err)
	}
	b.tasks[0].Status = "failed"
	attempt("", jobs[0].ID, 409)
}
