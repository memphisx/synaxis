//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestPermissionBridge(t *testing.T) {
	a := agent{dirty: make(chan struct{}, 1)}
	p := &proc{Session: &Session{ID: "s", Tool: "Claude Code", Status: "running"}}
	a.jobs = []*proc{p}
	cmd := exec.Command("true")
	cleanup, err := a.attachPermissionHook(cmd, p)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	t.Setenv("SYNAXIS_PERMISSION_SOCKET", strings.TrimPrefix(cmd.Env[0], "SYNAXIS_PERMISSION_SOCKET="))
	raw := `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"go test ./..."}}`
	done := make(chan string, 1)
	go func() { var out bytes.Buffer; permissionHook(strings.NewReader(raw), &out); done <- out.String() }()
	select {
	case <-a.dirty:
	case <-time.After(2 * time.Second):
		t.Fatal("request missing")
	}
	a.Lock()
	id := p.Permission.ID
	a.Unlock()
	if askLocal(strings.NewReader(raw)) {
		t.Fatal("concurrent approval")
	}
	a.apply(Command{ID: "s", RequestID: "wrong", Action: "permission", Input: "allow"})
	a.apply(Command{ID: "s", RequestID: id, Action: "permission", Input: "deny"})
	select {
	case reply := <-done:
		if !strings.Contains(reply, `"behavior":"deny"`) {
			t.Fatal(reply)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no reply")
	}
	h, _ := openHistory("", nil)
	a.Lock()
	defer a.Unlock()
	if p.Permission != nil || p.LastPermission.Decision != "deny" {
		t.Fatal("decision missing")
	}
	if err := h.observe("desk", []*Session{p.Session}, time.Now()); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(h.rows)
	if bytes.Contains(data, []byte("go test")) || !bytes.Contains(data, []byte("deny")) {
		t.Fatal(string(data))
	}
}
func TestInvalidHookDenied(t *testing.T) {
	t.Setenv("SYNAXIS_PERMISSION_SOCKET", "")
	var out bytes.Buffer
	permissionHook(strings.NewReader("{}"), &out)
	if !strings.Contains(out.String(), `"behavior":"deny"`) {
		t.Fatal(out.String())
	}
}
