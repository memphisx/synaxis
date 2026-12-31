package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const scanRoute = "POST /projects/scan/{name}"
const projectLimit = 100
const scanBodyLimit = 1024 << 10

type folderMetadata struct{ Summary, Branch, Commit, Subject string }

func (m folderMetadata) valid() bool {
	return len(m.Summary) <= 280 && len(m.Branch) <= 120 && len(m.Commit) <= 64 && len(m.Subject) <= 180 && !strings.ContainsAny(m.Summary+m.Branch+m.Commit+m.Subject, "\r\n\x00")
}

type projectFolder struct {
	Client, Path string
	Metadata     folderMetadata
	Tools        []string `json:",omitempty"`
}
type scanMatch struct {
	Path     string
	Metadata *folderMetadata `json:",omitempty"`
	Tools    []string
}
type scanResult struct{ Added, Updated, Existing int }

func (m scanMatch) project(client string) (project, bool) {
	if m.Path == "" || !validWorkspace(m.Path) || filepath.Clean(m.Path) != m.Path || m.Path == "/" || len(m.Tools) == 0 || len(m.Tools) > 3 {
		return project{}, false
	}
	p := project{Name: filepath.Base(m.Path), Folder: &projectFolder{Client: client, Path: m.Path, Tools: slices.Sorted(slices.Values(m.Tools))}}
	if m.Metadata != nil {
		if !m.Metadata.valid() {
			return project{}, false
		}
		p.Folder.Metadata = *m.Metadata
	}
	for _, tool := range m.Tools {
		if tool != "Claude Code" && tool != "Codex" && tool != "Hermes" {
			return project{}, false
		}
		p.Team = append(p.Team, projectRole{Role: tool, Tool: tool, Client: client, WorkDir: m.Path, Profile: "default"})
	}
	return p, p.valid()
}

func (p project) matchesFolder(f projectFolder) bool {
	if p.Folder != nil {
		return p.Folder.Client == f.Client && p.Folder.Path == f.Path
	}
	// Respect existing manually configured workspaces as well.
	return slices.ContainsFunc(p.Team, func(r projectRole) bool { return r.Client == f.Client && filepath.Clean(r.WorkDir) == f.Path }) || (len(p.Team) == 0 && p.Repository == f.Path)
}

// The worker can only propose directory names and known harnesses for itself.
// Never accept IDs, instructions, account choices or changes to existing team roles.
func (b *board) scanProjects(w http.ResponseWriter, r *http.Request, keys map[string]string) {
	w.Header().Set("Cache-Control", "no-store")
	name := r.PathValue("name")
	if !valid.MatchString(name) || !b.history.pairs.allows(r, name, keys) {
		w.WriteHeader(401)
		return
	}
	var matches []scanMatch
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, scanBodyLimit))
	dec.DisallowUnknownFields()
	if dec.Decode(&matches) != nil || len(matches) == 0 || len(matches) > projectLimit || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	b.Lock()
	defer b.Unlock()
	rows := slices.Clone(b.projects)
	var result scanResult
	for _, m := range matches {
		p, ok := m.project(name)
		if !ok {
			w.WriteHeader(400)
			return
		}
		if i := slices.IndexFunc(rows, func(existing project) bool { return existing.matchesFolder(*p.Folder) }); i >= 0 {
			prior := rows[i]
			if prior.Folder != nil && m.Metadata == nil {
				p.Folder.Metadata = prior.Folder.Metadata
			}
			if !prior.Archived && prior.Folder != nil && (prior.Folder.Metadata != p.Folder.Metadata || !slices.Equal(prior.Folder.Tools, p.Folder.Tools)) {
				rows[i].Folder = p.Folder
				rows[i].Revision++
				rows[i].Updated = time.Now().UTC()
				result.Updated++
			} else {
				result.Existing++
			}
			continue
		}
		if len(rows) >= projectLimit {
			w.WriteHeader(409)
			return
		}
		p.ID = rand.Text()
		p.Revision = 1
		p.Updated = time.Now().UTC()
		rows = append(rows, p)
		result.Added++
	}
	if result.Added+result.Updated > 0 && b.commitProjects(rows) != nil {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
