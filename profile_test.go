//go:build !controlplane

package main

import (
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
