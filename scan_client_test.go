//go:build !controlplane

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectScan(t *testing.T) {
	root := t.TempDir()
	for _, sub := range []string{".claude", ".codex", ".codex/internal/.claude", "tool/deep/.hermes", "ignored", ".git/cache/.codex", "node_modules/x/.codex"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(root, filepath.Join(root, "cycle")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "ignored", ".codex")); err != nil {
		t.Fatal(err)
	}
	write := func(file, text string) {
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("ignored/.claude", "not a directory")
	write(".claude/auth.json", "private credential")
	write("README.md", "# Example\n\nA tool for testing local project discovery.\n")
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-b", "feature/demo")
	git("add", "README.md")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "Add sample docs")
	var out bytes.Buffer
	if err := scanCommand([]string{"-dry-run", root}, &out); err != nil || !strings.Contains(out.String(), "1 projects found") || !strings.Contains(out.String(), "feature/demo") || !strings.Contains(out.String(), "Add sample docs") {
		t.Fatal(err, out.String())
	}
	b, err := openBoard(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("b", 64)
	b.history = &history{pairs: &pairings{rows: []pair{{Name: "desk", Digest: pairDigest(key), State: "active"}}}}
	mux := http.NewServeMux()
	mux.HandleFunc(scanRoute, func(w http.ResponseWriter, r *http.Request) { b.scanProjects(w, r, nil) })
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SYNAXIS_KEY", "")
	t.Setenv("SYNAXIS_KEY_FILE", "")
	path := pairedFile(os.Getenv("HOME"), "desk", server.URL)
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	scan := func(want string, extra ...string) {
		t.Helper()
		out.Reset()
		args := []string{"-client", "desk", "-server", server.URL, "-recursive"}
		if err := scanCommand(append(append(args, extra...), root), &out); err != nil || !strings.Contains(out.String(), want) || strings.Contains(out.String(), "private credential") {
			t.Fatalf("%v %s", err, out.String())
		}
	}
	scan("2 added")
	p := b.projects[0]
	if len(b.projects) != 2 || len(p.Team) != 2 || p.Folder.Metadata.Summary != "A tool for testing local project discovery." || p.Team[0].WorkDir != p.Folder.Path || b.projects[1].Name != "deep" {
		t.Fatal(b.projects)
	}
	p.Name = "Edited"
	p.Description = "Operator summary"
	p.Team = nil
	p.Folder = nil
	if _, err = b.saveProject(p); err != nil {
		t.Fatal(err)
	}
	revision := b.revision
	scan("2 unchanged")
	if revision != b.revision {
		t.Fatal("duplicate changed board")
	}
	write("README.md", "Updated project description.")
	scan("1 refreshed")
	scan("2 unchanged", "-no-metadata")
	p = b.projects[0]
	if p.Name != "Edited" || p.Description != "Operator summary" || p.Folder.Metadata.Summary != "Updated project description." || len(p.Team) != 0 {
		t.Fatal(p)
	}
	if err := os.Mkdir(filepath.Join(root, ".hermes"), 0700); err != nil {
		t.Fatal(err)
	}
	scan("1 refreshed", "-no-metadata")
	scan("2 unchanged")
	p = b.projects[0]
	if len(p.Team) != 0 || strings.Join(p.Folder.Tools, ",") != "Claude Code,Codex,Hermes" || p.Folder.Metadata.Summary != "Updated project description." {
		t.Fatal(p)
	}
	p.Archived = true
	if _, err = b.saveProject(p); err != nil {
		t.Fatal(err)
	}
	scan("2 unchanged")
	restored, err := openBoard(filepath.Dir(b.path), nil)
	if err != nil || len(restored.projects) != 2 || !restored.projects[0].Archived {
		t.Fatal(err)
	}
}
