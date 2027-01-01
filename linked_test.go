//go:build !controlplane

package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProfileLink(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SECRET_EXAMPLE", "should not inherit")
	root := filepath.Join(home, ".synaxis", "profiles")
	a := agent{root: root, links: linkRoot(home, "desk", "http://test"), tools: []string{"Claude Code", "Codex"}}
	for _, tc := range []struct{ cli, tool, dir, key, kind string }{
		{"claude", "Claude Code", "work profile", "CLAUDE_CONFIG_DIR", "Linked"},
		{"codex", "Codex", ".codex", "CODEX_HOME", "System default"},
	} {
		path := filepath.Join(home, tc.dir)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		args := []string{tc.cli, "work"}
		if tc.kind == "Linked" {
			args = append(args, path)
		}
		if err := configureLink(home, "desk", "http://test/", args, false); err != nil {
			t.Fatal(err)
		}
		if err := configureLink(home, "desk", "http://test", args, false); err == nil {
			t.Fatal("overwrote link")
		}
		info := a.machineInfo()
		if info.Links[tc.tool]["ext-work"] != tc.kind || !slices.Contains(info.Profiles[tc.tool], "ext-work") {
			t.Fatal(info)
		}
		raw, _ := json.Marshal(info)
		if strings.Contains(string(raw), home) {
			t.Fatal("reported local directory")
		}
		env, err := a.launchEnv(tc.tool, "ext-work")
		if err != nil || !slices.Contains(env, tc.key+"="+path) || !slices.Contains(env, "HOME="+home) || len(env) != 5+len(providerEnv(tc.tool, nil)) {
			t.Fatal(env, err)
		}
		other := agent{root: root, links: linkRoot(home, "desk", "http://other")}
		if _, err := other.launchEnv(tc.tool, "ext-work"); err == nil {
			t.Fatal("used another server's link")
		}
		if a.editProfile(Command{ID: "x", Tool: tc.tool, Operation: "archive", Profile: "ext-work"}) == "" {
			t.Fatal("archived link")
		}
		if err := configureLink(home, "desk", "http://test", args[:2], true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("unlink removed folder")
		}
		if _, err := a.launchEnv(tc.tool, "ext-work"); err == nil {
			t.Fatal("unlinked alias reused")
		}
	}
}

func TestProviderOpen(t *testing.T) {
	id := "01912345-aaaa-4444-bbbb-123456789012"
	for _, tc := range []struct{ tool, mode, id, want string }{
		{"Codex", "resume", "", "resume"}, {"Claude Code", "resume", id, "--resume " + id},
		{"Claude Code", "agents", "", "agents"}, {"Codex", "agents", "", "agents"},
		{"Claude Code", "attach", "abc123", "attach abc123"},
		{"Claude Code", "attach", "--help", ""}, {"Codex", "attach", "bad", ""},
		{"Codex", "resume", "--last", ""}, {"Shell", "agents", "", ""},
	} {
		c := Command{Tool: tc.tool, Open: tc.mode, Conversation: tc.id}
		args, err := clientArgs(c, tc.id, false, "")
		if (tc.want == "") != (err != nil) || strings.Join(args, " ") != tc.want {
			t.Fatal(tc, args, err)
		}
		c.TaskID = "task"
		if c.validOpen() {
			t.Fatal("provider mode accepted in automation")
		}
	}
	c := Command{Tool: "Codex", OneShot: &runOptions{}, Open: "resume", Conversation: id, Input: "hello"}
	args, err := clientArgs(c, id, false, "")
	if err != nil || !slices.Contains(args, id) || !slices.Contains(args, "resume") {
		t.Fatal(args, err)
	}
}

func TestLocalTerminal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\necho ready\nwhile read -r word; do echo response-$word; [ \"$word\" = finish ] && exit 0; done\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	a := agent{root: filepath.Join(dir, "profiles"), tools: []string{"Codex"}, localName: "desk", links: linkRoot(dir, "desk", "http://server")}
	if _, err := ensureProfile(a.root, "Codex", "main"); err != nil {
		t.Fatal(err)
	}
	if problem := a.editProfile(Command{ID: "select", Operation: "local-default", Tool: "Codex", Profile: "main"}); problem != "" {
		t.Fatal(problem)
	}
	defer func() {
		a.Lock()
		for _, p := range a.jobs {
			if p.Status == "running" {
				p.kill()
			}
		}
		a.Unlock()
		a.cleanup.Wait()
	}()
	connect := func(r localRequest) (net.Conn, *bufio.Reader, string) {
		t.Helper()
		server, client := net.Pipe()
		go func() { defer server.Close(); a.localTerminal(t.Context(), server) }()
		t.Cleanup(func() { client.Close() })
		client.SetDeadline(time.Now().Add(5 * time.Second))
		if err := json.NewEncoder(client).Encode(r); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(client)
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "OK ") {
			t.Fatal(line, err)
		}
		return client, reader, strings.TrimSpace(line[3:])
	}
	read := func(r *bufio.Reader, expect string) {
		t.Helper()
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatal(expect, err)
			}
			if strings.TrimSpace(line) == expect {
				return
			}
		}
	}
	c, r, id := connect(localRequest{Tool: "Codex", WorkDir: dir})
	if info := a.localInfo(); len(info.Sessions) != 1 || info.Sessions[0].Profile != "main" || info.Defaults["Codex"] != "main" {
		t.Fatal(info)
	}
	read(r, "ready")
	c.Write([]byte("first\n"))
	read(r, "response-first")
	c.Close()
	a.apply(Command{ID: id, Action: "input", Input: "second\n"})
	c, r, _ = connect(localRequest{ID: id})
	read(r, "response-first")
	read(r, "response-second")
	c.Write([]byte("finish\n"))
	read(r, "response-finish")
	c.Close()
}

func TestClaudeSystemLinkUsesNativeCredentialScope(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "unrelated")
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	a := agent{root: filepath.Join(home, ".synaxis", "profiles"), links: linkRoot(home, "desk", "http://test")}
	if err := configureLink(home, "desk", "http://test", []string{"claude", "personal"}, false); err != nil {
		t.Fatal(err)
	}
	env, err := a.launchEnv("Claude Code", "ext-personal")
	if err != nil || !slices.Contains(env, "HOME="+home) || slices.ContainsFunc(env, func(s string) bool { return strings.HasPrefix(s, "CLAUDE_CONFIG_DIR=") }) {
		t.Fatal(env, err)
	}
	managed, err := a.launchEnv("Claude Code", "Personal")
	if err != nil || !slices.Contains(managed, "CLAUDE_CONFIG_DIR="+filepath.Join(a.root, "Claude Code", "Personal")) {
		t.Fatal(managed, err)
	}
}
