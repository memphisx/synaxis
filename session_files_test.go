//go:build !controlplane

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessionWorkspace(t *testing.T) {
	dir := t.TempDir()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := agent{workspaceRoot: dir, launchRoot: root}
	if err = os.Mkdir(filepath.Join(dir, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "src", "code.go")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	if err = os.Symlink("src/code.go", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink("src", filepath.Join(dir, "alternate")); err != nil {
		t.Fatal(err)
	}
	cmd := Command{Operation: "read", Input: "src/code.go"}
	t.Setenv("SYNAXIS_CHAT_FILES", "")
	if _, ok := a.sessionFile(dir, cmd); ok {
		t.Fatal("implicit read")
	}
	t.Setenv("SYNAXIS_CHAT_FILES", "1")
	for _, p := range []string{"../code.go", "/etc/hosts", "src/../link", "link", "alternate/code.go", ".env", "src/a.pem"} {
		if _, ok := a.sessionFile(dir, Command{Operation: "read", Input: p}); ok {
			t.Errorf("read %s", p)
		}
	}
	data, ok := a.sessionFile(dir, cmd)
	if !ok || string(data) != "first" {
		t.Fatal(string(data))
	}
	listing, ok := a.sessionFile(dir, Command{Operation: "list"})
	if !ok || !bytes.Contains(listing, []byte("src/")) || bytes.Contains(listing, []byte("link")) {
		t.Fatal(string(listing))
	}
	cmd.Version = a.rememberVersion(dir, cmd.Input, data)
	write("second")
	cmd.Expected = a.rememberVersion(dir, cmd.Input, []byte("second"))
	t.Setenv("SYNAXIS_CHAT_RESTORE", "")
	if a.restoreFile(dir, cmd) {
		t.Fatal("restore without local consent")
	}
	t.Setenv("SYNAXIS_CHAT_RESTORE", "1")
	write("change")
	if a.restoreFile(dir, cmd) {
		t.Fatal("overwrote concurrent edit")
	}
	write("second")
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if a.restoreFile(dir, cmd) {
		t.Fatal("replaced read-only file")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "alias")
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if a.restoreFile(dir, cmd) {
		t.Fatal("replaced hard link")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if !a.restoreFile(dir, cmd) {
		t.Fatal("could not restore")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "first" {
		t.Fatal(err, string(b))
	}
	if a.restoreFile(dir, cmd) {
		t.Fatal("replayed restore")
	}
}
func TestStructuredAttachments(t *testing.T) {
	doc := chatAttachment{"notes.md", "text", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("context", 1500)))}
	pic := chatAttachment{"photo.jpg", "image", testImage(t)}
	pdf := chatAttachment{"book.pdf", "pdf", base64.StdEncoding.EncodeToString([]byte("%PDF-1.4"))}
	c := Command{Action: "start", Tool: "Claude Code", Input: "read", Attachments: []chatAttachment{doc, pic, pic, pdf}, OneShot: &runOptions{}}
	raw, _ := json.Marshal(c)
	req := httptest.NewRequest("POST", "/api", bytes.NewReader(raw))
	req.Header.Set("X-Synaxis-Image", "1")
	var got Command
	if !decodeCommand(httptest.NewRecorder(), req, &got) {
		t.Fatal("rejected valid attachments")
	}
	msg := claudeImageTurn(got)
	if strings.Count(msg, `"type":"image"`) != 2 || !strings.Contains(msg, `"type":"document"`) || !strings.Contains(msg, "notes.md") {
		t.Fatal("missing blocks")
	}
	args, err := runArgs(got, "")
	if err != nil || strings.Contains(strings.Join(args, " "), "notes.md") {
		t.Fatal("document passed in argv")
	}
	c.Tool = "Codex"
	c.OneShot.Native = true
	if c.validImage() {
		t.Fatal("unsupported document")
	}
	c.Attachments = c.Attachments[:3]
	if !c.validImage() {
		t.Fatal("text and images")
	}
	c.Attachments[0].Data = base64.StdEncoding.EncodeToString([]byte{0})
	if c.validImage() {
		t.Fatal("binary disguised as text")
	}
}

func TestChatPreview(t *testing.T) {
	var redirect atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirect.Load() {
			http.Redirect(w, r, "/other", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<h1>hello</h1>"))
	}))
	defer server.Close()
	t.Setenv("SYNAXIS_CHAT_PREVIEW_PORT", strings.TrimPrefix(server.URL, "http://127.0.0.1:"))
	if data, ok := sessionPreview(); !ok || string(data) != "<h1>hello</h1>" {
		t.Fatal(ok, string(data))
	}
	redirect.Store(true)
	if _, ok := sessionPreview(); ok {
		t.Fatal("redirect followed")
	}
	t.Setenv("SYNAXIS_CHAT_PREVIEW_PORT", "https://example.org")
	if previewPort() != "" {
		t.Fatal("accepted URL")
	}
}
func TestAttachmentTransport(t *testing.T) {
	c := Command{Action: "start", Tool: "Codex", Input: "read", OneShot: &runOptions{}, Attachments: []chatAttachment{{Name: "file", Kind: "text", Data: "YWJj"}}}
	args, err := runArgs(c, "")
	if err != nil || args[len(args)-1] != "-" || !strings.HasSuffix(c.textInput(), "abc") {
		t.Fatal(args, err)
	}
	c.Tool = "Hermes"
	if c.validImage() {
		t.Fatal("legacy Hermes accepted attachment")
	}
	c.OneShot.ACP = true
	if !c.validImage() {
		t.Fatal("ACP text rejected")
	}
}

func TestProjectReview(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := agent{workspaceRoot: base, launchRoot: root, gitMode: "read"}
	t.Setenv("SYNAXIS_CHAT_FILES", "1")
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(base, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("file", "first\n")
	write(".env", "excluded")
	write("other", "keep")
	for _, args := range [][]string{{"init"}, {"add", "file", ".env", "other"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = base
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SYNAXIS_CHAT_AUTOSAVE", "1")
	turn := Command{Action: "start", OneShot: &runOptions{}, WorkDir: base}
	if snap := a.beforeTurn(turn); snap == nil || snap.ID == "" || snap.Count != 2 {
		t.Fatal(snap)
	}
	results, ok := a.sessionFile(base, Command{Operation: "search", BranchRef: "FIRST"})
	if !ok || !strings.Contains(string(results), `"Path":"file"`) {
		t.Fatal(string(results))
	}
	b, ok := a.sessionFile(base, Command{Operation: "snapshot"})
	var r struct {
		ID             string
		Count, Skipped int
		Changed        []string
	}
	if !ok || json.Unmarshal(b, &r) != nil || r.Count != 2 || r.Skipped != 1 || r.ID == "" {
		t.Fatal(string(b))
	}
	write("file", "second\n")
	b, ok = a.sessionFile(base, Command{Operation: "snapshot-status", Version: r.ID})
	if !ok || json.Unmarshal(b, &r) != nil || strings.Join(r.Changed, ",") != "file" {
		t.Fatal(string(b))
	}
	c := Command{Operation: "snapshot-file", Input: "file", Version: r.ID}
	if b, ok = a.sessionFile(base, c); !ok || string(b) != "first\n" {
		t.Fatal(string(b))
	}
	a.snapshots[0].expires = time.Now().Add(-time.Hour)
	if _, ok = a.sessionFile(base, c); ok {
		t.Fatal("read expired checkpoint")
	}
}
func TestRestoreHunk(t *testing.T) {
	for _, tc := range []struct {
		saved, current string
		h              []int
		expected       string
	}{
		{"a\r\nb\r\nc", "x\r\ny\r\nz", []int{2, 1, 2, 1}, "x\r\nb\r\nz"},
		{"first\nlast", "last", []int{1, 1, 0, 0}, "first\nlast"},
		{"", "added", []int{0, 0, 1, 1}, ""},
		{"a", "x", []int{1, 1, 2, 1}, "invalid"},
		{"a", "x", nil, "invalid"},
	} {
		b, ok := restoreHunk([]byte(tc.saved), []byte(tc.current), tc.h)
		if ok != (tc.expected != "invalid") || ok && string(b) != tc.expected {
			t.Errorf("%+v: %q %v", tc, b, ok)
		}
	}
}
