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
type project struct {
	ID, Name, Goal, Repository, Instructions string
	Team                                     []projectRole
	BudgetUSD                                float64
	Archived                                 bool
	Revision                                 int
	Updated                                  time.Time
}

func (p project) valid() bool {
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 100 || strings.ContainsAny(p.Name, "\n\r\x00") || !validInstruction(p.Goal) || len(p.Repository) > 512 || strings.ContainsAny(p.Repository, "\n\r\x00") || len(p.Instructions) > 4096 || p.BudgetUSD < 0 || p.BudgetUSD > 1e9 || len(p.Team) > 24 {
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
	if !p.valid() {
		return project{}, errors.New("invalid project")
	}
	rows := slices.Clone(b.projects)
	if p.ID == "" {
		if p.Revision != 0 || len(rows) >= 100 {
			return project{}, errors.New("invalid revision or project limit reached")
		}
		p.ID = rand.Text()
		rows = append(rows, project{ID: p.ID})
	}
	i := slices.IndexFunc(rows, func(x project) bool { return x.ID == p.ID })
	if i < 0 || rows[i].Revision != p.Revision {
		return project{}, errors.New("project changed")
	}
	p.Revision++
	p.Updated = time.Now().UTC()
	rows[i] = p
	var err error
	if b.store != nil {
		err = b.store.save("projects", rows)
	} else {
		err = saveJSON(filepath.Join(filepath.Dir(b.path), ".projects.json"), rows)
	}
	if err != nil {
		return project{}, err
	}
	b.projects = rows
	b.revision = rand.Text()
	return p, nil
}
