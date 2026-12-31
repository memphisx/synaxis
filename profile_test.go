//go:build !controlplane

package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestLocalProfiles(t *testing.T) {
	root := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, tool := range []string{"Codex", "Claude Code", "Hermes"} {
		if err := os.WriteFile(filepath.Join(bin, binaries[tool]), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		tool, action string
		args         []string
	}{
		{"Codex", "setup", []string{"login"}},
		{"Codex", "status", []string{"login", "status"}},
		{"Claude Code", "setup", []string{"auth", "login"}},
		{"Claude Code", "status", []string{"auth", "status"}},
		{"Hermes", "setup", []string{"model"}},
	} {
		cmd, err := profileCommand(root, tc.action, tc.tool, "work")
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, tc.tool, "work")
		if cmd.Dir != dir || !slices.Equal(cmd.Env, providerEnv(tc.tool, profileEnv(dir))) || !slices.Equal(cmd.Args[1:], tc.args) || cmd.Stdout != os.Stdout {
			t.Fatalf("incorrect profile command for %s", tc.tool)
		}
	}
	for _, tc := range [][3]string{{"setup", "Shell", "x"}, {"status", "Hermes", "work"}, {"setup", "Codex", "../x"}, {"status", "Codex", "missing"}, {"unknown", "Codex", "work"}} {
		if _, err := profileCommand(root, tc[0], tc[1], tc[2]); err == nil {
			t.Fatal(tc)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Codex", "missing")); !os.IsNotExist(err) {
		t.Fatal("status created a directory")
	}
}

func TestProfileProbe(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Codex", "work"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct{ code, want string }{{"0", "confirmed"}, {"1", "unconfirmed"}, {"2", "unavailable"}} {
		if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n[ \"$*\" = 'login status' ] || exit 3\nexit "+tc.code+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if got := probeProfile(context.Background(), root, "Codex", "work"); got != tc.want {
			t.Fatalf("exit %s: %s", tc.code, got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := probeProfile(ctx, root, "Codex", "work"); got != "unavailable" {
		t.Fatal(got)
	}
}

func TestProfileLifecycle(t *testing.T) {
	a := agent{root: t.TempDir(), tools: []string{"Codex"}}
	edit := func(action, profile, dest string, ok bool) {
		t.Helper()
		err := a.editProfile(Command{Action: "edit-profile", Operation: action, ID: "request", Tool: "Codex", Profile: profile, NewName: dest})
		if (err == "") != ok {
			t.Fatalf("%s %s to %s: %s", action, profile, dest, err)
		}
	}
	edit("create", "../work", "", false)
	edit("create", "work", "", true)
	edit("create", "other", "", true)
	edit("rename", "work", "other", false)
	job := &Session{Profile: "work", Tool: "Codex", Status: "running"}
	a.jobs = []*proc{{Session: job}}
	edit("archive", "work", "", false)
	edit("rename", "work", "new", false)
	job.Status = "exited"
	job.CanContinue = true
	edit("rename", "work", "new", true)
	if job.CanContinue {
		t.Fatal("stale profile continuation")
	}
	edit("archive", "new", "", true)
	edit("create", "new", "", false)
	if _, err := ensureProfile(a.root, "Codex", "new"); err == nil {
		t.Fatal("recreated archived profile")
	}
	if !slices.Equal(a.machineInfo().Archived["Codex"], []string{"new"}) {
		t.Fatal("archive missing")
	}
	edit("restore", "new", "", true)
	if _, err := ensureProfile(a.root, "Codex", "new"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(a.root, "Codex", "linked")); err != nil {
		t.Fatal(err)
	}
	edit("archive", "linked", "", false)
	if _, err := ensureProfile(a.root, "Codex", "linked"); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestProfileDefaultsFollowDirectory(t *testing.T) {
	a := agent{root: t.TempDir(), tools: []string{"Codex"}}
	c := Command{ID: "request", Tool: "Codex", Profile: "team", Operation: "create"}
	edit := func() {
		t.Helper()
		if msg := a.editProfile(c); msg != "" {
			t.Fatal(msg)
		}
	}
	edit()
	d := profileDefaults{Model: "demo", Description: "For review", Color: "Teal", CPUPercent: 175, MemoryMiB: 2048, Effort: "high"}
	c.Operation, c.Defaults = "defaults", &d
	edit()
	d.MemoryMiB = -1
	if a.editProfile(c) == "" {
		t.Fatal("accepted invalid limit")
	}
	d.MemoryMiB = 2048
	c.Operation, c.Defaults, c.NewName = "rename", nil, "review"
	edit()
	c.Operation, c.Profile, c.NewName = "archive", "review", ""
	edit()
	if len(a.machineInfo().Defaults) != 0 {
		t.Fatal("archived metadata reported")
	}
	c.Operation = "restore"
	edit()
	if got := a.machineInfo().Defaults["Codex"]["review"]; !reflect.DeepEqual(got, d) {
		t.Fatal(got)
	}
	path := filepath.Join(a.root, "Codex", "review", profileSettings)
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".old", path); err != nil {
		t.Fatal(err)
	}
	if len(a.machineInfo().Defaults) != 0 {
		t.Fatal("followed metadata symlink")
	}
}

func TestRemoveArchivedOnly(t *testing.T) {
	a := agent{root: t.TempDir(), tools: []string{"Codex"}}
	c := Command{Action: "edit-profile", ID: "request", Operation: "purge", Profile: "old", Tool: "Codex", ConfirmProfile: "old"}
	dir, err := ensureProfile(a.root, c.Tool, c.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if a.editProfile(c) == "" {
		t.Fatal("removed active profile")
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	c.Operation = "archive"
	if msg := a.editProfile(c); msg != "" {
		t.Fatal(msg)
	}
	c.Operation = "purge"
	c.ConfirmProfile = "wrong"
	if a.editProfile(c) == "" {
		t.Fatal("missing confirmation")
	}
	c.ConfirmProfile = "old"
	if msg := a.editProfile(c); msg != "" {
		t.Fatal(msg)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("followed link")
	}
	if _, err := os.Stat(filepath.Join(a.root, c.Tool, archivedPrefix+c.Profile)); !os.IsNotExist(err) {
		t.Fatal("archive remains")
	}
}

func TestProfileConfirmationRetiresOnlyMatchingSignInAlerts(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Claude Code", "work"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n[ \"$*\" = 'auth status' ]\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	stamp := time.Now().Add(-time.Minute)
	job := func(profile, code string) *proc {
		return &proc{Session: &Session{Tool: "Claude Code", Profile: profile, ProviderIssue: code, ProviderIssueAt: &stamp}}
	}
	a := agent{root: root, tools: []string{"Claude Code"}, dirty: make(chan struct{}, 1), jobs: []*proc{job("work", "auth"), job("other", "auth"), job("work", "quota")}}
	a.Lock()
	a.checkProfile(Command{Tool: "Claude Code", Profile: "work"})
	a.Unlock()
	select {
	case <-a.dirty:
	case <-time.After(5 * time.Second):
		t.Fatal("probe timed out")
	}
	if a.check.State != "confirmed" || a.jobs[0].ProviderIssueAt != nil || a.jobs[0].ProviderIssue != "auth" || a.jobs[1].ProviderIssueAt == nil || a.jobs[2].ProviderIssueAt == nil {
		t.Fatal("incorrect confirmation scope", a.check)
	}
}

func TestManagedSignInMonitor(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a := agent{root: t.TempDir(), dirty: make(chan struct{}, 1), tools: []string{"Codex"}}
	if _, err := ensureProfile(a.root, "Codex", "test"); err != nil {
		t.Fatal(err)
	}
	c := Command{ID: "edit", Tool: "Codex", Profile: "test", Operation: "defaults", Defaults: &profileDefaults{WatchSignIn: true}}
	if msg := a.editProfile(c); msg != "" {
		t.Fatal(msg)
	}
	m := a.machineInfo()
	a.Lock()
	a.refreshSignIns(m, time.Now())
	a.Unlock()
	select {
	case <-a.dirty:
	case <-time.After(3 * time.Second):
		t.Fatal("no status")
	}
	a.Lock()
	defer a.Unlock()
	results := a.signIns(m)
	if len(results) != 1 || results[0].State != "unconfirmed" {
		t.Fatal(results)
	}
	a.refreshSignIns(m, time.Now().Add(time.Minute))
	if a.check != nil {
		t.Fatal("too soon")
	}
	a.setWatched(watchedProfile{"Codex", "test"}, "unconfirmed", time.Now().Add(time.Minute), time.Time{})
	if a.signIns(m)[0].Since != results[0].Since {
		t.Fatal("repeat notification")
	}
	delete(m.Defaults["Codex"], "test")
	a.refreshSignIns(m, time.Now())
	if len(a.watched) != 0 {
		t.Fatal("monitor remained enabled")
	}
}
