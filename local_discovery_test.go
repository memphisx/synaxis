//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalDiscovery(t *testing.T) {
	home := filepath.Join(t.TempDir(), strings.Repeat("long", 30))
	dir := filepath.Dir(socketPath(home, "", ""))
	t.Cleanup(func() { os.Remove(dir) })
	start := func(name, server string, online bool, id string) {
		t.Helper()
		a := &agent{localName: name, localServer: server, connected: online, jobs: []*proc{{Session: &Session{ID: id, Tool: "Codex", Profile: "work", Status: "running"}}}}
		close, err := a.broker(t.Context(), socketPath(home, name, server))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(close)
	}
	const url = "http://example.local:8080"
	start("desk", url, true, "first")
	start("lab", url, false, "second")
	for _, tc := range []struct{ name, server, id, want string }{
		{"", "", "", "desk"}, {"", "", "second", "lab"}, {"desk", "", "", "desk"}, {"", url + "/", "", "desk"},
	} {
		got, err := resolveLocal(home, tc.name, tc.server, tc.id)
		if err != nil || got != socketPath(home, tc.want, url) {
			t.Fatal(tc, got, err)
		}
	}
	start("other", url, true, "third")
	if _, err := resolveLocal(home, "", "", ""); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatal(err)
	}
	if _, err := resolveLocal(home, "", "", "unknown"); err == nil {
		t.Fatal("attached to unknown session")
	}
	if _, err := resolveLocal(home, "lab", "", ""); err == nil {
		t.Fatal("selected offline client")
	}
}

func TestLocalProfileSelection(t *testing.T) {
	home := t.TempDir()
	a := &agent{root: filepath.Join(home, ".synaxis", "profiles"), localName: "desk", links: linkRoot(home, "desk", "http://server"), tools: []string{"Codex", "Claude Code"}}
	c := Command{Action: "edit-profile", Operation: "local-default", Tool: "Codex", Profile: "work", ID: "select"}
	if a.editProfile(c) == "" {
		t.Fatal("accepted missing directory")
	}
	if _, err := ensureProfile(a.root, "Codex", "work"); err != nil {
		t.Fatal(err)
	}
	if err := a.editProfile(c); err != "" {
		t.Fatal(err)
	}
	restored := &agent{root: a.root, links: a.links, tools: a.tools}
	if d := restored.machineInfo().LocalProfiles; d["Codex"] != "work" || d["Claude Code"] != "" {
		t.Fatal(d)
	}
	restored.links = linkRoot(home, "desk", "http://other")
	if len(restored.machineInfo().LocalProfiles) != 0 {
		t.Fatal("shared between servers")
	}
	c.Operation = "archive"
	if a.editProfile(c) == "" {
		t.Fatal("archived selected profile")
	}
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := configureLink(home, "desk", "http://server", []string{"codex", "personal", path}, false); err != nil {
		t.Fatal(err)
	}
	c.Operation = "local-default"
	c.Profile = "ext-personal"
	if err := a.editProfile(c); err != "" {
		t.Fatal(err)
	}
	if err := configureLink(home, "desk", "http://server", []string{"codex", "personal"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.localJob(localRequest{Tool: "Codex", WorkDir: home}); err == nil || !strings.Contains(err.Error(), "ext-personal") {
		t.Fatal(err)
	}
	c.Operation = "local-reset"
	if err := a.editProfile(c); err != "" {
		t.Fatal(err)
	}
	if v, err := a.localDefault("Codex"); err != nil || v != "" {
		t.Fatal(v, err)
	}
}
