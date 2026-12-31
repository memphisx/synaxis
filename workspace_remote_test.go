//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteSources(t *testing.T) {
	conf := `{"example":"https://example.invalid/repo.git"}`
	for _, bad := range []string{"{}", "[]", strings.Replace(conf, "example", "../target", 1), strings.Replace(conf, "https", "http", 1), strings.Replace(conf, "https://", "https://user@", 1), strings.Replace(conf, ".git", ".git?key=foo", 1)} {
		if _, err := trustedRemotes(bad, "worktree"); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := trustedRemotes(conf, "read"); err == nil {
		t.Fatal("read only")
	}
	remotes, err := trustedRemotes(conf, "worktree")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bin := t.TempDir()
	if err = os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
case "$*" in
 *"clone "*"https://example.invalid/repo.git .") test "$GIT_ALLOW_PROTOCOL" = https && test "$GIT_TERMINAL_PROMPT" = 0 && touch cloned ;;
 *"rev-parse --verify HEAD") test -e cloned && echo 1234567890123456789012345678901234567890 ;;
 *) exit 1 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	a := agent{workspaceRoot: root, launchRoot: f, gitMode: "worktree", gitRemotes: remotes}
	c := Command{ID: "copy", Operation: "clone-remote", WorkDir: root, NewName: "unknown"}
	if r := a.workspaceGit(c); r.Error == "" {
		t.Fatal(r)
	}
	c.NewName = "example"
	if r := a.workspaceGit(c); r.Error != "" || r.Created != filepath.Join(root, c.NewName) {
		t.Fatal(r)
	}
	if r := a.workspaceGit(c); r.Error == "" {
		t.Fatal("overwrote existing folder")
	}
}
