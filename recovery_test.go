//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecoveryRestart(t *testing.T) {
	home := t.TempDir()
	key := filepath.Join(home, "key")
	if err := os.WriteFile(key, []byte(strings.Repeat("12", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := openRecovery(home, key, "desk", "http://synaxis")
	if err != nil {
		t.Fatal(err)
	}
	worker := func() *agent {
		return &agent{recovery: store, root: filepath.Join(home, "profiles"), tools: []string{"Codex"}}
	}
	const uuid = "01912345-aaaa-4444-bbbb-123456789012"
	fake := `#!/bin/sh
if [ "$2" = resume ]; then
 test "$5" = "` + uuid + `" || exit 1
 echo "continued"
fi
echo 'private transcript'
echo '{"type":"thread.started","thread_id":"` + uuid + `"}'
`
	if err := os.WriteFile(filepath.Join(home, "codex"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home)
	a := worker()
	a.apply(Command{Action: "start", Tool: "Codex", Profile: "myprofile", ID: "first", WorkDir: home, Input: "private prompt", OneShot: &runOptions{}})
	a.cleanup.Wait()
	if len(a.jobs) != 1 || !a.jobs[0].CanContinue {
		t.Fatal("run unavailable")
	}
	data, err := os.ReadFile(store.path)
	if err != nil || bytes.Contains(data, []byte(uuid)) || bytes.Contains(data, []byte("myprofile")) {
		t.Fatal("envelope", err)
	}
	var blob []byte
	if err := json.Unmarshal(data, &blob); err != nil {
		t.Fatal(err)
	}
	plain, err := store.cipher.Open(nil, nil, blob, store.scope)
	if err != nil || bytes.Contains(plain, []byte("private")) {
		t.Fatal("stored input or transcript", err)
	}
	other := worker()
	other.recovery, err = openRecovery(home, key, "desk", "http://different")
	if err != nil || other.restore() == nil {
		t.Fatal("server binding")
	}
	b := worker()
	if err := b.restore(); err != nil {
		t.Fatal(err)
	}
	if len(b.jobs) != 1 || !b.jobs[0].Recovered || len(b.jobs[0].Output) != 0 {
		t.Fatal("missing continuation")
	}
	b.apply(Command{Action: "start", ID: "next", Parent: "first", Input: "more"})
	b.cleanup.Wait()
	if len(b.jobs) != 2 || !bytes.Contains(b.jobs[1].Output, []byte("continued")) {
		t.Fatal("resume failed")
	}
	c := worker()
	if err := c.restore(); err != nil || len(c.jobs) != 1 || c.jobs[0].ID != "next" {
		t.Fatal("consumed parent restored", err)
	}
	c.jobs[0].saved = time.Now().Add(-8 * 24 * time.Hour)
	c.checkpoint()
	d := worker()
	if err := d.restore(); err != nil || len(d.jobs) > 0 {
		t.Fatal("expired record restored", err)
	}
}

func TestRecoveryPolicy(t *testing.T) {
	t.Setenv("SYNAXIS_RESUME_LIMIT", "2")
	t.Setenv("SYNAXIS_RESUME_MAX_AGE", "2h")
	policy, err := readRecoveryPolicy()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rows := []checkpoint{{ID: "newest", Saved: now}, {ID: "older", Saved: now.Add(-time.Hour)}, {ID: "expired", Saved: now.Add(-3 * time.Hour)}, {ID: "future", Saved: now.Add(time.Hour)}, {ID: "recent", Saved: now.Add(-time.Minute)}}
	all := policy
	all.limit = 12
	if got := all.retain(append([]checkpoint{}, rows...)); len(got) != 3 {
		t.Fatal(got)
	}
	if got := policy.retain(rows); len(got) != 2 || got[0].ID != "recent" || got[1].ID != "newest" {
		t.Fatal(got)
	}
	t.Setenv("SYNAXIS_RESUME_LIMIT", "13")
	if _, err := readRecoveryPolicy(); err == nil {
		t.Fatal("invalid limit")
	}
	t.Setenv("SYNAXIS_RESUME_MAX_AGE", "-1h")
	t.Setenv("SYNAXIS_RESUME_LIMIT", "")
	if _, err := readRecoveryPolicy(); err == nil {
		t.Fatal("invalid age")
	}
}

func TestInterruptedRecovery(t *testing.T) {
	home := t.TempDir()
	key := filepath.Join(home, "key")
	if err := os.WriteFile(key, []byte(strings.Repeat("32", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNAXIS_RESUME_RECORDING", "1")
	store, err := openRecovery(home, key, "lab", "https://test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ensureProfile(home, "Codex", "work"); err != nil {
		t.Fatal(err)
	}
	makeAgent := func() *agent { return &agent{recovery: store, root: home, tools: []string{"Codex"}} }
	a := makeAgent()
	for _, id := range []string{"old", "new"} {
		s := &Session{ID: id, Tool: "Codex", Profile: "work", OneShot: &runOptions{}, WorkDir: home, Status: "exited", Output: []byte("private event")}
		if id == "new" {
			s.Status = "running"
			s.Parent = "old"
		}
		a.jobs = append(a.jobs, &proc{Session: s, saved: time.Now().UTC(), thread: "01912345-aaaa-4444-bbbb-123456789012"})
	}
	if err = a.persistRecovery(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.path)
	if err != nil || bytes.Contains(raw, []byte("private event")) {
		t.Fatal("unexpected plaintext")
	}
	b := makeAgent()
	if err = b.restore(); err != nil {
		t.Fatal(err)
	}
	if len(b.jobs) != 2 || b.jobs[0].CanContinue || b.jobs[1].Status != "interrupted" || b.jobs[1].Parent != "old" || string(b.jobs[1].Output) != "private event" {
		t.Fatal("invalid restoration")
	}
	if _, ok := b.jobs[1].followUp(Command{Parent: "new", Input: "inspect changes"}); !ok {
		t.Fatal("cannot continue")
	}
	store.record = false
	c := makeAgent()
	if err = c.restore(); err != nil || len(c.jobs) != 1 || len(c.jobs[0].Output) != 0 || c.jobs[0].Status != "interrupted" {
		t.Fatal("recording opt out", err)
	}
}
