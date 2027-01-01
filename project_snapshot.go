//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"time"
)

// Access is serialized by snapshotLock. Keep contents on the client until
// the operator selects an individual file for comparison.
type projectSnapshot struct {
	id, base string
	expires  time.Time
	files    map[string][]byte
	skipped  int
}

func (a *agent) projectReview(base string, root *os.File, c Command) ([]byte, bool) {
	a.snapshotLock.Lock()
	defer a.snapshotLock.Unlock()
	now := time.Now()
	var found *projectSnapshot
	for i := range a.snapshots {
		s := &a.snapshots[i]
		if now.After(s.expires) {
			*s = projectSnapshot{}
			continue
		}
		if s.base == base && s.id == c.Version {
			found = s
		}
	}
	if c.Operation == "snapshot-file" {
		if found == nil {
			return nil, false
		}
		data, ok := found.files[c.Input]
		return data, ok
	}
	if c.Input != "" {
		return nil, false
	}
	report := struct {
		ID                   string
		Count, Skipped       int
		Changed, Unavailable []string
	}{}
	if c.Operation == "snapshot" {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		raw, partial, err := gitCommand(ctx, root, chatBlock, "ls-files", "-z", "--cached", "--", ".")
		if err != nil || partial || raw == "" {
			return nil, false
		}
		s := projectSnapshot{id: rand.Text(), base: base, expires: now.Add(time.Hour), files: make(map[string][]byte)}
		total := 0
		for _, path := range strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00") {
			if ctx.Err() != nil || len(s.files) >= 1024 || strings.Contains(path, "�") || !visibleFile(path) {
				s.skipped++
				continue
			}
			data, ok := a.sessionFile(base, Command{Operation: "read", Input: path})
			if !ok || total+len(data) > 16<<20 {
				s.skipped++
				continue
			}
			total += len(data)
			s.files[path] = data
		}
		if len(s.files) == 0 {
			return nil, false
		}
		a.snapshots[1] = a.snapshots[0]
		a.snapshots[0] = s
		found = &a.snapshots[0]
	} else {
		if found == nil {
			return nil, false
		}
		for path, data := range found.files {
			if time.Since(now) > 5*time.Second {
				return nil, false
			}
			current, ok := a.sessionFile(base, Command{Operation: "read", Input: path})
			if !ok {
				report.Unavailable = append(report.Unavailable, path)
			} else if !bytes.Equal(current, data) {
				report.Changed = append(report.Changed, path)
			}
		}
	}
	report.ID = found.id
	report.Count = len(found.files)
	report.Skipped = found.skipped
	data, err := json.Marshal(report)
	return data, err == nil && len(data) <= chatBlock
}

func (a *agent) beforeTurn(c Command) *ProjectCapture {
	if c.Action != "start" || c.OneShot == nil || !a.canInspectFiles() || a.gitMode == "" || os.Getenv("SYNAXIS_CHAT_AUTOSAVE") != "1" {
		return nil
	}
	dir := c.WorkDir
	if dir == "" {
		dir = a.workspaceRoot
	}
	capture := &ProjectCapture{At: time.Now().UTC()}
	raw, ok := a.sessionFile(dir, Command{Operation: "snapshot"})
	if !ok || json.Unmarshal(raw, capture) != nil {
		capture.ID = ""
	}
	return capture
}

func (a *agent) searchProject(base string, root *os.File, query string) ([]byte, bool) {
	if strings.TrimSpace(query) == "" || len(query) > 255 || strings.ContainsAny(query, "\n\r\x00") {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	raw, partial, err := gitCommand(ctx, root, chatBlock, "ls-files", "-z", "--cached", "--", ".")
	if err != nil {
		return nil, false
	}
	type hit struct {
		Path string
		Line int
		Text string
	}
	var report struct {
		Hits    []hit
		Partial bool
		Scanned int
	}
	report.Partial = partial
	query = strings.ToLower(query)
	total := 0
	files := strings.Split(raw, "\x00")
outer:
	for _, path := range files[:len(files)-1] {
		if ctx.Err() != nil || report.Scanned >= 2048 || total >= 32<<20 {
			report.Partial = true
			break
		}
		if !visibleFile(path) || strings.Contains(path, "�") {
			continue
		}
		data, ok := a.sessionFile(base, Command{Operation: "read", Input: path})
		if !ok {
			continue
		}
		total += len(data)
		report.Scanned++
		for i, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(strings.ToLower(line), query) {
				continue
			}
			text := []rune(strings.TrimSpace(line))
			report.Hits = append(report.Hits, hit{path, i + 1, string(text[:min(len(text), 160)])})
			if len(report.Hits) >= 80 {
				report.Partial = true
				break outer
			}
		}
	}
	b, err := json.Marshal(report)
	return b, err == nil && len(b) <= chatBlock
}
