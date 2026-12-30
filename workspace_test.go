//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceListing(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".hidden", "alpha team/.git", "beta"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	page := workspaceListing(root, "", "first")
	if page.Request != "first" || len(page.Dirs) != 2 || page.Dirs[0].Name != "alpha team" || !page.Dirs[0].Git || page.Dirs[1].Git {
		t.Fatal(page)
	}
	for _, path := range []string{"/", "..", "alpha team/..", "other", ".hidden", "alpha team/.git", "missing"} {
		if page := workspaceListing(root, path, "bad"); page.Error == "" || page.Path != "" || len(page.Dirs) != 0 {
			t.Fatal(page)
		}
	}
	if page := workspaceListing(root, "beta", "next"); page.Error != "" || page.Path != filepath.Join(root, "beta") {
		t.Fatal(page)
	}
	for i := 0; i < 135; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprint(i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if page := workspaceListing(root, "", "limit"); !page.Partial || len(page.Dirs) != 128 {
		t.Fatal(page)
	}
}

func TestStrictWorkspace(t *testing.T) {
	base := t.TempDir()
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "1")
	if checkWorkspaceMode("") == nil || checkWorkspaceMode("/") == nil || checkWorkspaceMode(base) != nil {
		t.Fatal("strict mode configuration")
	}
	root, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	target := filepath.Join(base, "chosen")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", base, target} {
		dir, err := openLaunchDir(root, base, path)
		if err != nil {
			t.Fatal(err)
		}
		dir.Close()
	}
	dir, err := openLaunchDir(root, base, target)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	moved := filepath.Join(base, "moved")
	if err := os.Rename(target, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), target); err != nil {
		t.Fatal(err)
	}
	info, err := dir.Stat()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(moved)
	if err != nil || !os.SameFile(info, want) {
		t.Fatal("changed directory after selection")
	}
	for _, path := range []string{target, target + "/child", base + "2", base + "/../other", base + "/.private", base + "/moved/..", "relative", t.TempDir()} {
		if _, err := openLaunchDir(root, base, path); err == nil {
			t.Fatal("allowed", path)
		}
	}
	a := agent{workspaceRoot: base, launchRoot: root, root: t.TempDir(), tools: []string{"Shell", "Codex"}}
	for i, c := range []Command{{Tool: "Shell"}, {Tool: "Codex", TaskID: "task", Input: "Build"}} {
		c.Action = "start"
		c.ID = fmt.Sprint(i)
		c.Profile = "default"
		c.WorkDir = target
		a.apply(c)
		if a.jobs[i].Status != "failed" || a.jobs[i].tty != nil {
			t.Fatal("worker accepted a symlink")
		}
	}
	if page := listWorkspace(t.TempDir(), "", "different", root); page.Error == "" {
		t.Fatal("accepted replacement browse root")
	}
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "typo")
	if checkWorkspaceMode(base) == nil {
		t.Fatal("invalid setting accepted")
	}
}
