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
	ProjectID string `json:",omitempty"`
	Paused    bool   `json:",omitempty"`
	ID, Name  string
	Number    int
}
type stageInput struct {
	Number          int
	To, Description string
}

func (b *board) createWorkflow(name string, stages []stageInput, now time.Time, projectID string, roles ...string) (string, error) {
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
		if s.Number < 1 || s.Number < last || s.Number > last+1 || b.keys[s.To] == "" || !validInstruction(s.Description) {
			return "", errors.New("invalid stage")
		}
		last = s.Number
		status := "blocked"
		if last == 1 {
			status = "pending"
		}
		rows = append(rows, task{Assignment: role, ID: rand.Text(), To: s.To, Description: s.Description, Status: status, Created: now, Updated: now, Workflow: &factoryStage{ProjectID: projectID, ID: workflow, Name: name, Number: s.Number}})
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
	switch changed.Status {
	case "completed":
		for _, t := range rows {
			if t.Workflow != nil && t.Workflow.ID == step.ID && t.Workflow.Number == step.Number && t.Status != "completed" {
				return
			}
		}
	case "cancelled", "rejected":
	default:
		return
	}
	for i, t := range rows {
		if t.Workflow == nil || t.Workflow.ID != step.ID || t.Status != "blocked" {
			continue
		}
		if changed.Status == "completed" {
			if t.Workflow.Number != step.Number+1 {
				continue
			}
			rows[i].Status = "pending"
		} else {
			rows[i].Status = "rejected"
		}
		rows[i].Updated = now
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
		switch t.Status {
		case "blocked", "pending":
			t.Status = "rejected"
		case "ready", "failed", "interrupted":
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
