//go:build !controlplane

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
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
		if cmd.Dir != dir || !slices.Equal(cmd.Env, profileEnv(dir)) || !slices.Equal(cmd.Args[1:], tc.args) || cmd.Stdout != os.Stdout {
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
