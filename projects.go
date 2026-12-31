package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Project details are operator-only. The workflow reference contains no
// project instructions, provider names, profile settings or workspace paths.
type projectRole struct {
	Role, Client, Tool, Profile, WorkDir, Model string
}
type noteSource struct {
	TaskID, Workflow, Client string
	Stage                    int
	Commit                   *stageCommit `json:",omitempty"`
}
type projectNote struct {
	Source      *noteSource `json:",omitempty"`
	Title, Text string
	Version     int
	At          time.Time
}

type projectBrief struct {
	Goal, Instructions, Repository string
	Revision                       int
	At                             time.Time
}
type project struct {
	NotifyBudget                             bool           `json:",omitempty"`
	BudgetAlert                              *budgetAlert   `json:",omitempty"`
	Description                              string         `json:",omitempty"`
	Folder                                   *projectFolder `json:",omitempty"`
	PriorBriefs                              []projectBrief `json:",omitempty"`
	EnforceBudget                            bool           `json:",omitempty"`
	Notes                                    []projectNote  `json:",omitempty"`
	ID, Name, Goal, Repository, Instructions string
	Team                                     []projectRole
	BudgetUSD                                float64
	Archived                                 bool
	Revision                                 int
	Updated                                  time.Time
}

func (p project) valid() bool {
	if len(p.Description) > 1024 || strings.ContainsRune(p.Description, 0) || strings.TrimSpace(p.Name) == "" || len(p.Name) > 100 || strings.ContainsAny(p.Name, "\n\r\x00") || (!validInstruction(p.Goal) && !(p.Folder != nil && p.Goal == "")) || len(p.Repository) > 512 || strings.ContainsAny(p.Repository, "\n\r\x00") || len(p.Instructions) > 4096 || ((p.EnforceBudget || p.NotifyBudget) && p.BudgetUSD <= 0) || p.BudgetUSD < 0 || p.BudgetUSD > 1e9 || len(p.Team) > 24 {
		return false
	}
	for i, r := range p.Team {
		if strings.TrimSpace(r.Role) == "" || len(r.Role) > 80 || !valid.MatchString(r.Client) || binaries[r.Tool] == "" || r.Tool == "Shell" || !valid.MatchString(r.Profile) || !validWorkspace(r.WorkDir) || (r.Model != "" && !modelID.MatchString(r.Model)) {
			return false
		}
		if slices.ContainsFunc(p.Team[:i], func(x projectRole) bool { return strings.EqualFold(x.Role, r.Role) }) {
			return false
		}
	}
	return true
}
func (b *board) loadProjects() error {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(b.path), ".projects.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &b.projects)
}
func (b *board) saveProject(p project) (project, error) {
	p.Name = strings.TrimSpace(p.Name)
	rows := slices.Clone(b.projects)
	if p.ID == "" {
		if p.Revision != 0 || len(rows) >= projectLimit {
			return project{}, errors.New("invalid revision or project limit reached")
		}
		p.ID = rand.Text()
		rows = append(rows, project{ID: p.ID})
	}
	i := slices.IndexFunc(rows, func(x project) bool { return x.ID == p.ID })
	if i < 0 || rows[i].Revision != p.Revision {
		return project{}, errors.New("project changed")
	}
	// Project edits cannot replace or forge the independently versioned notes.
	previous := rows[i]
	p.Folder = previous.Folder
	// Delivery state belongs to the dispatcher, never to an operator draft.
	p.BudgetAlert = previous.BudgetAlert
	if p.BudgetUSD != previous.BudgetUSD || !p.NotifyBudget {
		p.BudgetAlert = nil
	}
	if p.NotifyBudget && !previous.NotifyBudget && (b.history == nil || !b.history.enabled) {
		return project{}, errors.New("notification channel unavailable")
	}
	if !p.valid() {
		return project{}, errors.New("invalid project")
	}
	p.Notes = previous.Notes
	p.PriorBriefs = previous.PriorBriefs
	if previous.Revision > 0 && (previous.Goal != p.Goal || previous.Instructions != p.Instructions || previous.Repository != p.Repository) {
		old := projectBrief{Goal: previous.Goal, Instructions: previous.Instructions, Repository: previous.Repository, Revision: previous.Revision, At: previous.Updated}
		p.PriorBriefs = append([]projectBrief{old}, previous.PriorBriefs[:min(4, len(previous.PriorBriefs))]...)
	}
	return b.commitProject(rows, i, p)
}
func (b *board) commitProject(rows []project, i int, p project) (project, error) {
	p.Revision++
	p.Updated = time.Now().UTC()
	rows[i] = p
	if err := b.commitProjects(rows); err != nil {
		return project{}, err
	}
	return p, nil
}
func (b *board) commitProjects(rows []project) error {
	var err error
	if b.store != nil {
		err = b.store.save("projects", rows)
	} else {
		err = saveJSON(filepath.Join(filepath.Dir(b.path), ".projects.json"), rows)
	}
	if err != nil {
		return err
	}
	b.projects = rows
	b.revision = rand.Text()
	return nil
}

// Updates use the latest version of the selected title for conflict detection.
// Retain five snapshots per title, newest first, with up to eight titles.
func (b *board) saveNote(q taskRequest, now time.Time) (projectNote, error) {
	title := strings.TrimSpace(q.Description)
	if title == "" || len(title) > 80 || strings.ContainsAny(title, "\r\n\x00") || !validInstruction(q.Result) {
		return projectNote{}, errors.New("invalid note")
	}
	rows := slices.Clone(b.projects)
	i := slices.IndexFunc(rows, func(p project) bool { return p.ID == q.ProjectID && !p.Archived })
	if i < 0 {
		return projectNote{}, errors.New("project unavailable")
	}
	p := rows[i]
	note := projectNote{Title: title, Text: q.Result, At: now, Version: 1}
	if q.ID != "" {
		for _, t := range b.tasks {
			if t.ID == q.ID && t.Status == "completed" && t.Workflow != nil && t.Workflow.ProjectID == p.ID && t.Result == q.Result {
				note.Source = &noteSource{TaskID: t.ID, Workflow: t.Workflow.Name, Client: t.To, Stage: t.Workflow.Number, Commit: t.Handoff}
				break
			}
		}
		if note.Source == nil {
			return projectNote{}, errors.New("published result unavailable or changed")
		}
	}
	next := []projectNote{{}}
	count, titles := 0, map[string]bool{}
	for _, old := range p.Notes {
		titles[old.Title] = true
		if strings.EqualFold(old.Title, title) {
			count++
			if count == 1 {
				note.Version = old.Version + 1
				note.Title = old.Title
			}
			if count >= 5 {
				continue
			}
		}
		next = append(next, old)
	}
	if (count == 0 && len(titles) >= 8) || note.Version-1 != q.Version {
		return projectNote{}, errors.New("note changed or limit reached")
	}
	next[0] = note
	p.Notes = next
	_, err := b.commitProject(rows, i, p)
	return note, err
}

var errBudget = errors.New("project spending target reached or usage unavailable")

// Hold history before the board. The same retained attempts and prices feed
// the dashboard. This gate cannot predict the price of a run already admitted.
func (b *board) budgetReached(t task) bool {
	if t.Workflow == nil || t.Workflow.ProjectID == "" {
		return false
	}
	id := t.Workflow.ProjectID
	i := slices.IndexFunc(b.projects, func(p project) bool { return p.ID == id })
	if i < 0 || !b.projects[i].EnforceBudget {
		return false
	}
	if b.history == nil {
		return true
	}
	return b.projectCost(id) >= b.projects[i].BudgetUSD*(1-1e-12)
}

func (b *board) projectCost(id string) float64 {
	type run struct{ client, id string }
	linked := map[run]bool{}
	for _, row := range b.tasks {
		if row.Workflow == nil || row.Workflow.ProjectID != id {
			continue
		}
		if row.SessionID != "" {
			linked[run{row.To, row.SessionID}] = true
		}
		for _, attempt := range row.Previous {
			if attempt.SessionID != "" {
				linked[run{row.To, attempt.SessionID}] = true
			}
		}
	}
	var total float64
	for client, records := range b.history.rows {
		for _, r := range records {
			key := run{client, r.ID}
			if !linked[key] || r.Usage == nil {
				continue
			}
			delete(linked, key)
			price := r.Usage.USD
			if price == nil {
				price = r.Usage.EstimatedUSD
			}
			if price != nil && *price >= 0 {
				total += *price
			}
		}
	}
	return total
}
