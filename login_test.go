//go:build !controlplane

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestPrivateProfileLogin(t *testing.T) {
	owner, key := strings.Repeat("o", 24), strings.Repeat("k", 24)
	mux := hub(owner, map[string]string{"lab": key})
	request := func(method, path, token string, data any, status int) string {
		t.Helper()
		b, _ := json.Marshal(data)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d, expected %d", path, w.Code, status)
		}
		return w.Body.String()
	}
	rep := Report{Instance: "host", Node: Node{Tools: []string{"Claude Code", "Shell"}, CanProfileLogin: true}}
	sync := func() { request("POST", "/sync/lab", key, rep, 200) }
	sync()
	c := Command{Action: "profile-login", Operation: "begin", Node: "lab", Profile: "work", Tool: "Shell"}
	request("POST", "/api", owner, c, 409)
	c.Tool = "Claude Code"
	request("POST", "/api", key, c, 401)
	id := request("POST", "/api", owner, c, 200)
	request("POST", "/api", owner, c, 409)
	output := []byte("fake-private-login-instructions")
	rep.Login = &loginFrame{ID: id, State: "running", Output: output}
	rep.Ack = 1
	sync()
	c.Operation = "poll"
	request("POST", "/api", owner, c, 409)
	c.ID = id
	encoded := base64.StdEncoding.EncodeToString(output)
	if !strings.Contains(request("POST", "/api", owner, c, 200), encoded) {
		t.Fatal("missing private prompt")
	}
	for _, path := range []string{"/api", "/history"} {
		body := request("GET", path, owner, nil, 200)
		if strings.Contains(body, id) || strings.Contains(body, encoded) {
			t.Fatal("private login leaked to " + path)
		}
	}
	c.Operation = "input"
	c.Input = "fixture-reply"
	if durable(c) {
		t.Fatal("login input must never be persisted")
	}
	request("POST", "/api", owner, c, 200)
	c.Operation = "cancel"
	request("POST", "/api", owner, c, 200)
	sync()
	c.Operation = "poll"
	request("POST", "/api", owner, c, 409)
}

func TestClaudeProfileIdentity(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS identity")
	}
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ANTHROPIC_API_KEY", "not-inherited")
	a := &agent{root: root}
	env, err := a.launchEnv("Claude Code", "work")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"HOME=" + home, "USER=" + u.Username, "LOGNAME=" + u.Username, "CLAUDE_CONFIG_DIR=" + filepath.Join(root, "Claude Code", "work")} {
		if !slices.Contains(env, item) {
			t.Fatal("wrong Claude login context")
		}
	}
	if slices.Contains(env, "ANTHROPIC_API_KEY=not-inherited") {
		t.Fatal("inherited provider secret")
	}
}

func TestClaudeLoginSaveFailure(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	err := os.WriteFile(filepath.Join(bin, "claude"), []byte(`#!/bin/sh
[ "$*" = 'auth login' ] || exit 2
echo "Couldn't save your login. Check the Mac's keychain."
exit 1
`), 0700)
	if err != nil {
		t.Fatal(err)
	}
	a := &agent{root: t.TempDir(), tools: []string{"Claude Code"}}
	a.apply(Command{Action: "profile-login", Operation: "begin", ID: "fixture", Tool: "Claude Code", Profile: "work"})
	a.cleanup.Wait()
	if a.login.frame.State != "keychain" || len(a.login.frame.Output) > 0 || len(a.jobs) > 0 {
		t.Fatal("expected a sanitized credential storage error outside session history")
	}
}
