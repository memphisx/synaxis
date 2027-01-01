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

type decision struct {
	By     string `json:",omitempty"`
	Action string
	At     time.Time
}

// Keep links to retained runs without copying terminal output or private drafts.
const attemptLimit = 32

type previousAttempt struct {
	SessionID, Status  string
	RunDir, BaseCommit string
	Reopened           time.Time
}

type taskMessage struct {
	Artifact string `json:",omitempty"`
	From     string
	Text     string
	At       time.Time
}

type scheduledRun struct {
	Candidates      []string `json:",omitempty"`
	RetryRateLimit  bool     `json:",omitempty"`
	ReportWorkflow  string   `json:",omitempty"`
	MaxCPU          int      `json:",omitempty"`
	MinAvailableMiB int      `json:",omitempty"`
	Priority        int      `json:",omitempty"`
	MaxDelayMinutes int      `json:",omitempty"`
	At              time.Time
	Tool, Profile   string
	TimeoutMinutes  int
}
type stageRetry struct {
	Tool, Profile  string
	TimeoutMinutes int
	Options        runOptions
	Limits         Limits
	Watch          bool
}
type task struct {
	ReviewLog     []reviewEvent     `json:",omitempty"`
	Trigger       string            `json:",omitempty"`
	SourceTask    string            `json:",omitempty"`
	RequestKind   string            `json:",omitempty"`
	StageRetry    *stageRetry       `json:",omitempty"`
	RetryAfter    time.Time         `json:",omitzero"`
	SeriesID      string            `json:",omitempty"`
	Occurrence    int               `json:",omitempty"`
	TotalRuns     int               `json:",omitempty"`
	Schedule      *scheduledRun     `json:",omitempty"`
	Messages      []taskMessage     `json:",omitempty"`
	Previous      []previousAttempt `json:",omitempty"`
	OlderAttempts int               `json:",omitempty"`

	BaseCommit                                string        `json:",omitempty"`
	RunDir                                    string        `json:",omitempty"`
	Handoff                                   *stageCommit  `json:",omitempty"`
	Assignment                                *projectRole  `json:",omitempty"`
	Choices                                   []string      `json:",omitempty"`
	Decisions                                 []decision    `json:",omitempty"`
	Workflow                                  *factoryStage `json:",omitempty"`
	Supervisor                                *supervision  `json:",omitempty"`
	SessionID                                 string
	ID, From, To, Description, Status, Result string
	Created, Updated                          time.Time
}
type taskRequest struct {
	Artifact                                                 string        `json:",omitempty"`
	Runs                                                     int           `json:",omitempty"`
	IntervalMinutes                                          int           `json:",omitempty"`
	Version                                                  int           `json:",omitempty"`
	Schedule                                                 *scheduledRun `json:",omitempty"`
	Roles                                                    []string      `json:",omitempty"`
	Project                                                  *project      `json:",omitempty"`
	ProjectID                                                string        `json:",omitempty"`
	Choices                                                  []string      `json:",omitempty"`
	Stages                                                   []stageInput  `json:",omitempty"`
	Action, ID, To, Description, Result, Revision, SessionID string
}
type taskList struct {
	BudgetChannel bool      `json:",omitempty"`
	Projects      []project `json:",omitempty"`
	Revision      string
	Clients       []string
	Tasks         []task
}

type board struct {
	history  *history
	projects []project
	store    *clusterStore
	sync.Mutex
	revision string
	path     string
	keys     map[string]string
	tasks    []task
}

func openBoard(dir string, keys map[string]string) (*board, error) {
	b := &board{revision: rand.Text(), path: filepath.Join(dir, ".delegations.json"), keys: keys}
	if err := b.loadProjects(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	return b, json.Unmarshal(data, &b.tasks)
}

// A dashboard operator can dispatch work to a paired client without giving
// that machine a separate MCP identity or permission to query other clients.
func (b *board) destinations() map[string]string {
	if b.history == nil {
		return b.keys
	}
	return b.history.pairs.names(b.keys)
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

func validChoices(choices []string) bool {
	if len(choices) == 1 || len(choices) > 8 {
		return false
	}
	for i, option := range choices {
		if option == "" || len(option) > 160 || strings.TrimSpace(option) != option || strings.ContainsAny(option, "\r\n\x00") || slices.Contains(choices[:i], option) {
			return false
		}
	}
	return true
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
	if b.history != nil && (q.Action == "claim" || q.Action == "approve") {
		b.history.mu.Lock()
		defer b.history.mu.Unlock()
	}
	b.Lock()
	defer b.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if q.Action == "list" {
		targets := b.keys
		revision := b.revision
		if actor == "" {
			targets = b.destinations()
			if len(targets) != len(b.keys) {
				names := make([]string, 0, len(targets))
				for name := range targets {
					names = append(names, name)
				}
				sort.Strings(names)
				revision += "-" + pairDigest(strings.Join(names, ","))
			}
		}
		if actor == "" && q.Revision == revision {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		out := taskList{Clients: []string{}, Tasks: []task{}}
		if actor == "" {
			out.Revision = revision
			out.Projects = b.projects
			out.BudgetChannel = b.history != nil && b.history.enabled
		}
		for client := range targets {
			if client != actor {
				out.Clients = append(out.Clients, client)
			}
		}
		sort.Strings(out.Clients)
		for _, t := range b.tasks {
			if actor == "" || (t.Schedule == nil && t.Supervisor == nil && (actor == t.From || (actor == t.To && t.Status != "blocked" && t.Status != "pending" && t.Status != "rejected"))) {
				if actor != "" {
					if t.From != actor {
						t.SourceTask = ""
					}
					t.Decisions = publicDecisions(t.Decisions)
					t.Assignment = nil
					t.StageRetry = nil
					t.Previous = nil
					t.OlderAttempts = 0
					t.RunDir = ""
					t.Handoff = nil
					t.BaseCommit = ""
				}
				out.Tasks = append(out.Tasks, t)
			}
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	rows := slices.Clone(b.tasks)
	now := time.Now().UTC()
	if slices.Contains([]string{"pause-workflow", "resume-workflow", "cancel-workflow"}, q.Action) {
		if actor != "" {
			w.WriteHeader(403)
			return
		}
		if !controlWorkflow(rows, q.ID, q.Action, now) {
			w.WriteHeader(409)
			return
		}
		if err := b.commit(rows); err != nil {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"ID": q.ID})
		return
	}
	if q.Action == "note" {
		if actor != "" {
			w.WriteHeader(403)
			return
		}
		note, err := b.saveNote(q, now)
		if err != nil {
			w.WriteHeader(409)
			return
		}
		json.NewEncoder(w).Encode(note)
		return
	}
	if q.Action == "project" {
		if actor != "" || q.Project == nil {
			w.WriteHeader(403)
			return
		}
		p, err := b.saveProject(*q.Project)
		if err != nil {
			w.WriteHeader(409)
			return
		}
		json.NewEncoder(w).Encode(p)
		return
	}
	if q.Action == "append-stage" {
		if actor != "" {
			w.WriteHeader(403)
			return
		}
		if err := b.extend(q, now); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"ID": q.ID})
		return
	}
	if q.Action == "workflow" {
		if actor != "" {
			w.WriteHeader(403)
			return
		}
		id, err := b.createWorkflow(q.Description, q.Stages, now, q.ProjectID, q.Roles...)
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"ID": id})
		return
	}
	var updated task
	if q.Action == "schedule" || q.Action == "schedule-series" {
		if actor != "" {
			w.WriteHeader(403)
			return
		}
		s := q.Schedule
		if s == nil || s.RetryRateLimit && s.MaxDelayMinutes <= 5 || s.MaxCPU < 0 || s.MaxCPU > 100 || s.MinAvailableMiB < 0 || s.MinAvailableMiB > 16777216 || s.Priority < -1 || s.Priority > 1 || s.MaxDelayMinutes < 0 || s.MaxDelayMinutes > maxRunMinutes || !s.At.After(now) || b.destinations()[q.To] == "" || !validInstruction(q.Description) || binaries[s.Tool] == "" || s.Tool == "Shell" || !valid.MatchString(s.Profile) || s.TimeoutMinutes < 0 || s.TimeoutMinutes > maxRunMinutes {
			http.Error(w, "Invalid task or scheduled time", 400)
			return
		}
		if len(s.Candidates) > 0 {
			targets := b.destinations()
			if len(s.Candidates) < 2 || len(s.Candidates) > 8 || s.Candidates[0] != q.To {
				http.Error(w, "Choose two to eight eligible clients including the destination", 400)
				return
			}
			for i, name := range s.Candidates {
				if targets[name] == "" || slices.Contains(s.Candidates[:i], name) {
					http.Error(w, "Invalid or duplicate candidate", 400)
					return
				}
			}
		}
		if (q.Action == "schedule-series") != (q.Runs > 1) || q.Runs < 0 || q.Runs > 31 || (q.Runs <= 1 && q.IntervalMinutes != 0) || (q.Runs > 1 && (q.IntervalMinutes < 60 || q.IntervalMinutes > 10080 || s.MaxDelayMinutes == 0 || s.MaxDelayMinutes >= q.IntervalMinutes)) {
			http.Error(w, "Invalid repeat interval, count or dispatch window", 400)
			return
		}
		if s.ReportWorkflow != "" && (len(q.Description) > 1024 || !slices.ContainsFunc(b.tasks, func(t task) bool { return t.Workflow != nil && t.Workflow.ID == s.ReportWorkflow })) {
			http.Error(w, "Choose an existing workflow and up to 1024 bytes of context", 400)
			return
		}
		batch := make([]task, max(1, q.Runs))
		series := ""
		if q.Runs > 1 {
			series = rand.Text()
		}
		for i := range batch {
			spec := *s
			spec.At = s.At.UTC().Add(time.Duration(i*q.IntervalMinutes) * time.Minute)
			batch[i] = task{ID: rand.Text(), To: q.To, Status: "waiting", Description: q.Description, Schedule: &spec, Created: now, Updated: now}
			if series != "" {
				batch[i].SeriesID = series
				batch[i].Occurrence = i + 1
				batch[i].TotalRuns = q.Runs
			}
		}
		updated = batch[0]
		if err := b.insertMany(batch); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		json.NewEncoder(w).Encode(updated)
		return
	}
	linked := q.Action == "review" || q.Action == "assist"
	if q.Action == "propose" || q.Action == "ask" || linked {
		if !validInstruction(q.Description) {
			w.WriteHeader(400)
			return
		}
		status := "pending"
		if q.Action == "ask" {
			if actor == "" || q.To != "" || !validChoices(q.Choices) {
				w.WriteHeader(400)
				return
			}
			for _, t := range rows {
				if t.Status == "question" && t.From == actor && t.Description == q.Description && slices.Equal(t.Choices, q.Choices) {
					json.NewEncoder(w).Encode(t)
					return
				}
			}
			status = "question"
		} else {
			if (actor != "" && b.keys[q.To] == "") || b.destinations()[q.To] == "" || actor == q.To {
				w.WriteHeader(400)
				return
			}
			if actor == "" {
				status = "ready"
			}
		}
		updated = task{ID: rand.Text(), From: actor, To: q.To, Description: q.Description, Status: status, Created: now, Updated: now}
		if q.Action == "ask" {
			updated.Choices = q.Choices
		}
		if linked {
			// Only the claimant may invite a peer. No inherited instructions,
			// permissions, files or nested requests.
			if actor == "" || !slices.ContainsFunc(rows, func(t task) bool {
				return t.ID == q.ID && t.To == actor && t.Status == "claimed" && t.SourceTask == "" && t.Schedule == nil && t.Supervisor == nil && !t.held()
			}) {
				w.WriteHeader(409)
				return
			}
			for _, other := range rows {
				if other.SourceTask != q.ID || closedTask(other.Status) {
					continue
				}
				if other.RequestKind == q.Action && other.To == q.To && other.Description == q.Description && other.Status == "pending" {
					json.NewEncoder(w).Encode(other)
					return
				}
				w.WriteHeader(409)
				return
			}
			updated.RequestKind = q.Action
			updated.SourceTask = q.ID
		}
		if err := b.insert(updated); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		json.NewEncoder(w).Encode(updated)
		return
	} else {
		i := slices.IndexFunc(rows, func(t task) bool { return t.ID == q.ID })
		if i < 0 {
			w.WriteHeader(409)
			return
		}
		t := &rows[i]
		if t.held() && slices.Contains([]string{"claim", "approve", "reopen"}, q.Action) {
			w.WriteHeader(409)
			return
		}
		if (actor == "" && q.Action == "approve" && t.Status == "pending" || actor == t.To && q.Action == "claim" && t.Status == "ready") && b.budgetReached(*t) {
			if actor == "" {
				http.Error(w, errBudget.Error(), 409)
			} else {
				w.WriteHeader(409)
			}
			return
		}
		switch {
		case actor == "" && q.Action == "approve" && t.Status == "pending" && b.destinations()[t.To] != "":
			if t.Workflow != nil && q.Description != "" {
				if !validInstruction(q.Description) {
					w.WriteHeader(400)
					return
				}
				t.Description = q.Description
			}
			t.Status = "ready"
		case actor == "" && q.Action == "answer" && t.Status == "question" && (len(t.Choices) == 0 || slices.Contains(t.Choices, q.Result)) && len(q.Result) <= 8192 && strings.TrimSpace(q.Result) != "":
			t.Status = "completed"
			t.Result = q.Result
		case actor == "" && q.Action == "reject" && (t.Status == "pending" || t.Status == "question"):
			t.Status = "rejected"
		case actor == "" && q.Action == "publish" && q.SessionID == t.SessionID && t.Status == "review" && strings.TrimSpace(q.Result) != "" && len(q.Result) <= 8192:
			t.Result = q.Result
			t.Status = "completed"
		case actor == "" && q.Action == "retry-review" && t.Supervisor != nil && t.Status == "failed" && t.SessionID != "" && t.SessionID == q.SessionID && len(t.Previous) == 0:
			// A confirmed failure may be retried once on the same client. An
			// interrupted review could still be running and is never replayed.
			t.Previous = []previousAttempt{{SessionID: t.SessionID, Status: t.Status, Reopened: now}}
			t.SessionID = ""
			t.Status = "waiting"
		case actor == "" && q.Action == "reopen" && t.Schedule == nil && t.Supervisor == nil && slices.Contains([]string{"failed", "interrupted", "review"}, t.Status):
			if t.Workflow != nil {
				if t.SessionID == "" || t.SessionID != q.SessionID {
					w.WriteHeader(http.StatusConflict)
					return
				}
				t.Previous = append(slices.Clone(t.Previous), previousAttempt{
					SessionID: t.SessionID, Status: t.Status, RunDir: t.RunDir, BaseCommit: t.BaseCommit, Reopened: now,
				})
				if len(t.Previous) > attemptLimit {
					t.OlderAttempts += len(t.Previous) - attemptLimit
					t.Previous = t.Previous[len(t.Previous)-attemptLimit:]
				}
			}
			t.Status = "ready"
			t.SessionID = ""
			t.RunDir = ""
			t.BaseCommit = ""
			t.Handoff = nil
			t.StageRetry = nil
			t.RetryAfter = time.Time{}
		case actor == "" && q.Action == "cancel-series" && t.SeriesID != "" && t.Status == "waiting":
			for j := range rows {
				if rows[j].SeriesID == t.SeriesID && rows[j].Status == "waiting" {
					rows[j].Status = "cancelled"
					rows[j].Updated = now
				}
			}
		case actor == "" && q.Action == "cancel" && slices.Contains([]string{"watching", "waiting", "ready", "claimed", "failed", "interrupted", "review"}, t.Status):
			t.Status = "cancelled"
			t.StageRetry = nil
			t.RetryAfter = time.Time{}
		case q.Action == "message" && t.Supervisor == nil && t.Status == "claimed" && (actor == "" || actor == t.From || actor == t.To):
			text := strings.TrimSpace(q.Description)
			limit := 2048
			if q.Artifact != "" {
				if actor == "" || actor != t.To || !valid.MatchString(q.Artifact) {
					w.WriteHeader(400)
					return
				}
				limit = 8192
				text = q.Description
			}
			if strings.TrimSpace(text) == "" || len(text) > limit || strings.ContainsRune(text, 0) {
				w.WriteHeader(400)
				return
			}
			if len(t.Messages) >= 32 {
				w.WriteHeader(409)
				return
			}
			t.Messages = append(slices.Clone(t.Messages), taskMessage{From: actor, Text: text, At: now, Artifact: q.Artifact})
		case actor == t.To && q.Action == "claim" && t.Status == "ready":
			t.Status = "claimed"
		case actor == t.To && q.Action == "complete" && t.Status == "claimed" && len(q.Result) <= 8192 && strings.TrimSpace(q.Result) != "":
			t.Status = "completed"
			t.Result = q.Result
		default:
			w.WriteHeader(409)
			return
		}
		if actor == "" && slices.Contains([]string{"approve", "reject", "answer", "publish"}, q.Action) {
			by, _ := r.Context().Value(reviewerContext{}).(string)
			t.Decisions = append(slices.Clone(t.Decisions), decision{Action: q.Action, At: now, By: by})
		}
		t.Updated = now
		updated = *t
		if q.Action != "message" {
			advanceWorkflow(rows, updated, now)
		}
	}
	if err := b.commit(rows); err != nil {
		w.WriteHeader(500)
		return
	}
	if actor != "" {
		if updated.From != actor {
			updated.SourceTask = ""
		}
		updated.Decisions = publicDecisions(updated.Decisions)
		updated.Assignment = nil
		updated.StageRetry = nil
		updated.Previous = nil
		updated.OlderAttempts = 0
		updated.RunDir = ""
		updated.Handoff = nil
		updated.BaseCommit = ""
	}
	json.NewEncoder(w).Encode(updated)
}

// Persist the reservation before queueing a command. A concurrent MCP claim
// and an operator launch must never both win for the same task.
func (b *board) reserve(c *Command) error {
	b.Lock()
	defer b.Unlock()
	rows := slices.Clone(b.tasks)
	for i, t := range rows {
		if t.held() || t.ID != c.TaskID || t.To != c.Node || t.Status != "ready" || b.destinations()[t.To] == "" {
			continue
		}
		if b.budgetReached(t) {
			return errBudget
		}
		if c.SourceTask != "" {
			base := stageBase(rows, *c)
			if base == "" || c.BaseCommit != "" && c.BaseCommit != base {
				return errors.New("invalid source stage")
			}
			c.BaseCommit = base
		}
		if c.BaseCommit != "" {
			if t.Workflow == nil || !commitID.MatchString(c.BaseCommit) || c.WorkDir == "" {
				return errors.New("invalid source stage")
			}
			rows[i].BaseCommit = c.BaseCommit
		}
		rows[i].StageRetry = nil
		if c.RetryStage {
			if t.Workflow == nil || c.OneShot == nil || len(t.Previous) != 0 || c.BaseCommit != "" || c.SourceTask != "" {
				return errors.New("stage retry unavailable")
			}
			rows[i].StageRetry = &stageRetry{Tool: c.Tool, Profile: c.Profile, TimeoutMinutes: c.TimeoutMinutes, Options: *c.OneShot, Limits: c.Limits, Watch: c.Watch}
			c.RetryStage = false
		}
		rows[i].Status = "dispatched"
		rows[i].SessionID = c.ID
		if t.Workflow != nil {
			rows[i].RunDir = c.WorkDir
		}
		rows[i].Updated = time.Now().UTC()
		c.Input = t.Description
		return b.commit(rows)
	}
	return errors.New("task unavailable")
}

func (b *board) commit(rows []task) error {
	for i := range rows {
		t := &rows[i]
		if t.Supervisor == nil {
			continue
		}
		n := len(t.ReviewLog)
		if n > 0 && t.ReviewLog[n-1].Status == t.Status && t.ReviewLog[n-1].Client == t.To {
			continue
		}
		t.ReviewLog = append(slices.Clone(t.ReviewLog[max(0, n-15):]), reviewEvent{At: t.Updated, Status: t.Status, Client: t.To})
	}
	var err error
	if b.store != nil {
		err = b.store.save("tasks", rows)
	} else {
		err = saveJSON(b.path, rows)
	}
	if err != nil {
		return err
	}
	b.tasks = rows
	b.revision = rand.Text()
	return nil
}

// Only a fresh client report can establish that a session disappeared.
// Ignore commands still waiting for acknowledgement.
func (b *board) reconcile(name string, sessions []*Session, waiting []Command) error {
	b.Lock()
	defer b.Unlock()
	var rows []task
	for i, t := range b.tasks {
		if t.To != name || (t.Status != "dispatched" && t.Status != "running") {
			continue
		}
		if slices.ContainsFunc(waiting, func(c Command) bool { return c.ID == t.SessionID && c.Action == "start" }) {
			continue
		}
		status := "interrupted"
		rateLimited := false
		for _, s := range sessions {
			if s.ID != t.SessionID {
				continue
			}
			switch s.Status {
			case "running":
				status = "running"
			case "exited":
				status = "review"
			default:
				status = "failed"
				rateLimited = s.ProviderIssue == "rate" && strings.HasPrefix(s.Status, "exit status ")
			}
			break
		}
		if status == t.Status {
			continue
		}
		if rows == nil {
			rows = slices.Clone(b.tasks)
		}
		now := time.Now().UTC()
		if t.StageRetry != nil && status != "running" {
			if rateLimited && t.Workflow != nil && len(t.Previous) == 0 {
				rows[i].RetryAfter = now.Add(5 * time.Minute)
				status = "waiting"
			} else {
				rows[i].StageRetry = nil
			}
		}
		if rateLimited && t.Schedule != nil && t.Schedule.RetryRateLimit && len(t.Previous) == 0 && now.Add(5*time.Minute).Before(t.Schedule.At.Add(time.Duration(t.Schedule.MaxDelayMinutes)*time.Minute)) {
			rows[i].RetryAfter = now.Add(5 * time.Minute)
			rows[i].Previous = []previousAttempt{{SessionID: t.SessionID, Status: status, Reopened: now}}
			rows[i].SessionID = ""
			status = "waiting"
		}
		rows[i].Status = status
		rows[i].Updated = now
	}
	if rows == nil {
		return nil
	}
	return b.commit(rows)
}

// The caller holds the board lock.
func (b *board) insert(t task) error { return b.insertMany([]task{t}) }

// A directory entry deliberately omits session IDs, profiles, host information,
// paths and tool output. Only clients already on the MCP board are eligible.
type agentSummary struct {
	Client    string
	Online    bool
	Harnesses []string
	Running   int
	Available int
}
type agentDirectory struct{ Agents []agentSummary }

func directory(keys map[string]string, peers map[string]*peer, actor string, now time.Time) agentDirectory {
	result := agentDirectory{Agents: []agentSummary{}}
	for name := range keys {
		if name == actor {
			continue
		}
		info := agentSummary{Client: name, Harnesses: []string{}}
		if p := peers[name]; p != nil && now.Sub(p.Seen) < 5*time.Second {
			info.Online = true
			info.Available = max(0, p.slots())
			for _, tool := range []string{"Codex", "Claude Code", "Hermes", "Synaxis"} {
				if p.supportsTask(tool) {
					info.Harnesses = append(info.Harnesses, tool)
				}
			}
			for _, s := range p.Sessions {
				if s.Status == "running" {
					info.Running++
				}
			}
		}
		result.Agents = append(result.Agents, info)
	}
	sort.Slice(result.Agents, func(i, j int) bool { return result.Agents[i].Client < result.Agents[j].Client })
	return result
}

func publicDecisions(src []decision) []decision {
	out := slices.Clone(src)
	for i := range out {
		out[i].By = ""
	}
	return out
}
