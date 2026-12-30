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
	ID, Name string
	Number   int
}
type stageInput struct {
	Number          int
	To, Description string
}

func (b *board) createWorkflow(name string, stages []stageInput, now time.Time) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || len(stages) < 2 || len(stages) > 12 {
		return "", errors.New("invalid workflow")
	}
	rows := make([]task, 0, len(stages))
	workflow := rand.Text()
	last := 0
	for _, s := range stages {
		if s.Number < 1 || s.Number < last || s.Number > last+1 || b.keys[s.To] == "" || !validInstruction(s.Description) {
			return "", errors.New("invalid stage")
		}
		last = s.Number
		status := "blocked"
		if last == 1 {
			status = "pending"
		}
		rows = append(rows, task{ID: rand.Text(), To: s.To, Description: s.Description, Status: status, Created: now, Updated: now, Workflow: &factoryStage{ID: workflow, Name: name, Number: s.Number}})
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
