package main

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"
)

// Stages with equal numbers can run in parallel. A completed stage unlocks
// the next group for operator review, never directly for execution.
type factoryStage struct {
	RequireCommit bool   `json:",omitempty"`
	Hook          string `json:",omitempty"`
	Event         string `json:",omitempty"`
	Index         int    `json:",omitempty"`
	Needs         []int  `json:",omitempty"`
	ProjectID     string `json:",omitempty"`
	Paused        bool   `json:",omitempty"`
	ID, Name      string
	Number        int
}
type stageInput struct {
	Number          int
	To, Description string
	Needs           []int `json:",omitempty"`
	RequireCommit   bool  `json:",omitempty"`
}

func (b *board) createWorkflow(name string, stages []stageInput, now time.Time, projectID string, roles ...string) (string, error) {
	return b.createPlan(name, stages, now, projectID, "", "", roles)
}
func validStages(stages []stageInput, keys map[string]string) bool {
	last := 0
	for i, s := range stages {
		if (s.RequireCommit && s.Number == 1) || s.Number < 1 || s.Number < last || s.Number > last+1 || keys[s.To] == "" || !validInstruction(s.Description) {
			return false
		}
		for j, id := range s.Needs {
			if id < 1 || id > i || stages[id-1].Number >= s.Number || slices.Contains(s.Needs[:j], id) {
				return false
			}
		}

		last = s.Number
	}
	return true
}
func (b *board) createPlan(name string, stages []stageInput, now time.Time, projectID, hook, event string, roles []string) (string, error) {
	if !validStages(stages, b.destinations()) {
		return "", errors.New("invalid stage or dependencies")
	}
	if projectID != "" && !slices.ContainsFunc(b.projects, func(p project) bool { return p.ID == projectID && !p.Archived }) {
		return "", errors.New("project unavailable")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || len(stages) < 2 || len(stages) > 12 {
		return "", errors.New("invalid workflow")
	}
	rows := make([]task, 0, len(stages))
	workflow := rand.Text()
	last := 0
	if len(roles) > 0 && len(roles) != len(stages) {
		return "", errors.New("invalid assignment count")
	}
	for i, s := range stages {
		var role *projectRole
		if len(roles) > 0 && roles[i] != "" {
			for _, p := range b.projects {
				if p.ID != projectID {
					continue
				}
				for _, r := range p.Team {
					if r.Client == s.To && r.Role == roles[i] {
						role = &r
						break
					}
				}
			}
			if role == nil {
				return "", errors.New("role unavailable")
			}
		}
		last = s.Number
		status := "blocked"
		if last == 1 {
			status = "pending"
		}
		rows = append(rows, task{Assignment: role, ID: rand.Text(), To: s.To, Description: s.Description, Status: status, Created: now, Updated: now, Workflow: &factoryStage{Hook: hook, Event: event, Index: i + 1, RequireCommit: s.RequireCommit, Needs: slices.Clone(s.Needs), ProjectID: projectID, ID: workflow, Name: name, Number: s.Number}})
	}
	return workflow, b.insertMany(rows)
}
func validInstruction(text string) bool {
	return strings.TrimSpace(text) != "" && len(text) <= 4096 && !strings.ContainsRune(text, 0)
}
func advanceWorkflow(rows []task, changed task, now time.Time) {
	step := changed.Workflow
	if step == nil {
		return
	}
	if !slices.Contains([]string{"completed", "cancelled", "rejected"}, changed.Status) {
		return
	}
	// Task rows stay in plan order, so rejections propagate in one pass.
	var group []int
	for i, t := range rows {
		if t.Workflow != nil && t.Workflow.ID == step.ID {
			group = append(group, i)
		}
	}
	for _, i := range group {
		t := &rows[i]
		if t.Status != "blocked" {
			continue
		}
		w := t.Workflow
		total, done := 0, 0
		rejected, skipped, published := false, false, false
		for _, j := range group {
			dep := rows[j]
			if len(w.Needs) > 0 {
				if !slices.Contains(w.Needs, dep.Workflow.Index) {
					continue
				}
			} else if dep.Workflow.Number != w.Number-1 {
				continue
			}
			total++
			switch dep.Status {
			case "completed":
				done++
				published = published || (dep.Handoff != nil && commitID.MatchString(dep.Handoff.Head))
			case "skipped":
				skipped = true
			case "cancelled", "rejected":
				rejected = true
			}
		}
		if rejected {
			t.Status = "rejected"
		} else if skipped {
			t.Status = "skipped"
		} else if total > 0 && total == done && (len(w.Needs) == 0 || total == len(w.Needs)) {
			t.Status = "pending"
			if w.RequireCommit && !published {
				t.Status = "skipped"
			}
		} else {
			continue
		}
		t.Updated = now
	}
}

func closedTask(status string) bool {
	return slices.Contains([]string{"completed", "rejected", "cancelled", "skipped"}, status)
}

// Retain all siblings of an active workflow. Evict a finished group together.
func (b *board) insertMany(add []task) error {
	rows := slices.Clone(b.tasks)
	active := map[string]bool{}
	for _, t := range rows {
		if t.Workflow != nil && !closedTask(t.Status) {
			active[t.Workflow.ID] = true
		}
	}
	for len(rows)+len(add) > 250 {
		i := len(rows) - 1
		for ; i >= 0; i-- {
			t := rows[i]
			if closedTask(t.Status) && (t.Workflow == nil || !active[t.Workflow.ID]) {
				break
			}
		}
		if i < 0 {
			return errors.New("task board full")
		}
		if group := rows[i].Workflow; group != nil {
			rows = slices.DeleteFunc(rows, func(t task) bool { return t.Workflow != nil && t.Workflow.ID == group.ID })
		} else {
			rows = slices.Delete(rows, i, i+1)
		}
	}
	return b.commit(append(add, rows...))
}

func (t task) held() bool {
	return t.Workflow != nil && t.Workflow.Paused
}

// Work already claimed or dispatched can finish. Never expose a cancelled
// instruction that had not yet been approved to the destination client.
func controlWorkflow(rows []task, id, action string, now time.Time) bool {
	changed := false
	for i := range rows {
		t := &rows[i]
		if t.Workflow == nil || t.Workflow.ID != id {
			continue
		}
		stage := *t.Workflow
		stage.Paused = action == "pause-workflow"
		if !closedTask(t.Status) && stage.Paused != t.held() {
			changed = true
		}
		t.Workflow = &stage
		if action != "cancel-workflow" {
			continue
		}
		if t.StageRetry != nil {
			t.StageRetry = nil
			t.RetryAfter = time.Time{}
			changed = true
		}
		switch t.Status {
		case "blocked", "pending":
			t.Status = "rejected"
		case "ready", "failed", "interrupted", "waiting":
			t.Status = "cancelled"
		default:
			continue
		}
		changed = true
		t.Updated = now
		t.Decisions = append(slices.Clone(t.Decisions), decision{Action: action, At: now})
	}
	return changed
}

// A handoff is operator metadata. Only the selected immutable commit is
// sent to another worker. It must already exist in that worker's repository.
type stageCommit struct {
	Head, Branch, Repository string
}

func (b *board) publishStage(c Command, p *peer) error {
	g := p.Git
	invalid := errors.New("invalid stage snapshot")
	if g == nil || c.RequestID == "" || g.Request != c.RequestID || g.SessionID == "" || g.SessionID != c.ID || g.Error != "" || g.Created != "" || g.Status != "" || g.Conflicts != "" || !commitID.MatchString(g.Head) || len(c.Input) > 8192 || strings.TrimSpace(c.Input) == "" {
		return invalid
	}
	if !slices.ContainsFunc(p.Sessions, func(s *Session) bool { return s.ID == c.ID && s.WorkDir == g.Path && s.Status == "exited" }) {
		return invalid
	}
	b.Lock()
	defer b.Unlock()
	rows := slices.Clone(b.tasks)
	for i := range rows {
		t := &rows[i]
		if t.ID != c.TaskID || t.To != c.Node || t.Workflow == nil || t.Status != "review" || t.SessionID != c.ID || t.RunDir == "" || t.RunDir != g.Path {
			continue
		}
		now := time.Now().UTC()
		t.Handoff = &stageCommit{Head: g.Head, Branch: g.Branch, Repository: g.Repository}
		t.Result = c.Input
		t.Updated = now
		t.Status = "completed"
		t.Decisions = append(slices.Clone(t.Decisions), decision{Action: "publish", At: now})
		advanceWorkflow(rows, *t, now)
		return b.commit(rows)
	}
	return invalid
}

func (b *board) stageBase(c Command) string {
	b.Lock()
	defer b.Unlock()
	return stageBase(b.tasks, c)
}

func stageBase(tasks []task, c Command) string {
	var target, source task
	for _, t := range tasks {
		if t.ID == c.TaskID {
			target = t
		}
		if t.ID == c.SourceTask {
			source = t
		}
	}
	if target.Workflow == nil || source.Workflow == nil || target.Workflow.ID != source.Workflow.ID ||
		target.To != c.Node || target.Status != "ready" || target.held() ||
		source.Workflow.Number >= target.Workflow.Number || source.Status != "completed" || source.Handoff == nil || !commitID.MatchString(source.Handoff.Head) {
		return ""
	}
	return source.Handoff.Head
}

// A diff request can only read the launch revision of the session under
// review. Never forward arbitrary revision expressions from the browser.
func (b *board) reviewBase(c Command) string {
	b.Lock()
	defer b.Unlock()
	for _, t := range b.tasks {
		if t.Workflow != nil && t.ID == c.TaskID && t.To == c.Node && t.SessionID == c.Parent && t.RunDir == c.WorkDir && t.Status == "review" && commitID.MatchString(t.BaseCommit) {
			return t.BaseCommit
		}
	}
	return ""
}

// Append only at the end so existing task indices and dependency edges stay stable.
// Call under the board lock. Version is the task count the operator reviewed.
func (b *board) extend(q taskRequest, now time.Time) error {
	invalid := errors.New("workflow changed or cannot be extended")
	if q.Version < 2 || q.Version >= 12 || b.destinations()[q.To] == "" || !validInstruction(q.Description) || len(b.tasks) >= 250 {
		return invalid
	}
	last, count := -1, 0
	for i, t := range b.tasks {
		f := t.Workflow
		if f == nil || f.ID != q.ID {
			continue
		}
		if f.Paused || f.Hook != "" || t.Status == "skipped" || t.Status == "cancelled" || t.Status == "rejected" {
			return invalid
		}
		count++
		last = i
	}
	if count != q.Version {
		return invalid
	}
	prior := b.tasks[last].Workflow
	stage := &factoryStage{ID: q.ID, Name: prior.Name, Index: count + 1, Number: prior.Number + 1, ProjectID: prior.ProjectID}
	status := "pending"
	for _, t := range b.tasks {
		if t.Workflow != nil && t.Workflow.ID == q.ID && t.Workflow.Number == prior.Number && t.Status != "completed" {
			status = "blocked"
		}
	}
	added := task{ID: rand.Text(), Workflow: stage, To: q.To, Status: status, Description: q.Description, Created: now, Updated: now, Decisions: []decision{{Action: "append", At: now}}}
	return b.commit(slices.Insert(slices.Clone(b.tasks), last+1, added))
}
