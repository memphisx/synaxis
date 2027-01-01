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

// Access is serialized by agent.listing. Keep contents on the client until
// the operator selects an individual file for comparison.
type projectSnapshot struct {
	id, base string
	expires  time.Time
	files    map[string][]byte
	skipped  int
}

func (a *agent) projectReview(base string, root *os.File, c Command) ([]byte, bool) {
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
