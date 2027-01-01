//go:build !controlplane

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const permissionLimit = 32768

type hookRequest struct {
	Event string          `json:"hook_event_name"`
	Tool  string          `json:"tool_name"`
	Input json.RawMessage `json:"tool_input"`
	CWD   string          `json:"cwd"`
}

// A separate invocation by the provider hook has no operator or client key.
// Only this invocation receives its matching decision via the local socket.
func permissionHook(in io.Reader, out io.Writer) {
	behavior := "deny"
	if askLocal(in) {
		behavior = "allow"
	}
	json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PermissionRequest", "decision": map[string]string{"behavior": behavior}}})
}
func askLocal(in io.Reader) bool {
	path := os.Getenv("SYNAXIS_PERMISSION_SOCKET")
	if path == "" {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(in, permissionLimit+1))
	if err != nil || len(raw) > permissionLimit {
		return false
	}
	var req hookRequest
	if json.Unmarshal(raw, &req) != nil || !req.valid() {
		return false
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Minute))
	if json.NewEncoder(conn).Encode(req) != nil {
		return false
	}
	var reply string
	return json.NewDecoder(conn).Decode(&reply) == nil && reply == "allow"
}
func (r hookRequest) valid() bool {
	return r.Event == "PermissionRequest" && valid.MatchString(r.Tool) && len(r.Input) > 0 && r.Input[0] == '{' && len(r.CWD) <= 4096
}

func (a *agent) attachPermissionHook(cmd *exec.Cmd, p *proc) (func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("/tmp", "synaxis-request-")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "request.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	done := make(chan struct{})
	closeHook := func() { close(done); listener.Close(); os.Remove(dir) }
	if p.Tool != "Synaxis" {
		command := "'" + strings.ReplaceAll(exe, "'", "'\\''") + "' -permission-hook"
		settings, _ := json.Marshal(map[string]any{"hooks": map[string]any{"PermissionRequest": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 310}}}}}})
		cmd.Args = append([]string{cmd.Args[0], "--settings", string(settings)}, cmd.Args[1:]...)
	}
	cmd.Env = append(cmd.Env, "SYNAXIS_PERMISSION_SOCKET="+path)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go a.review(conn, p, done)
		}
	}()
	return closeHook, nil
}

func (a *agent) review(conn net.Conn, p *proc, done <-chan struct{}) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Minute))
	var req hookRequest
	if json.NewDecoder(io.LimitReader(conn, permissionLimit*2)).Decode(&req) != nil || !req.valid() {
		return
	}
	json.NewEncoder(conn).Encode(a.askPermission(p, req, done))
}

func (a *agent) askPermission(p *proc, req hookRequest, done <-chan struct{}) string {
	var body bytes.Buffer
	if !req.valid() || json.Compact(&body, req.Input) != nil || body.Len() > permissionLimit {
		return "deny"
	}
	request := &permissionRequest{ID: rand.Text(), Tool: req.Tool, Input: body.String(), CWD: req.CWD, Expires: time.Now().Add(4 * time.Minute).UTC()}
	return a.askCard(p, request, done)
}
func (a *agent) askCard(p *proc, request *permissionRequest, done <-chan struct{}) string {
	reply := make(chan string, 1)
	a.Lock()
	if p.Status != "running" || p.Stopping || p.Permission != nil {
		a.Unlock()
		return "deny"
	}
	p.Permission = request
	p.permissionReply = reply
	a.Unlock()
	a.notify()
	result := "expired"
	timer := time.NewTimer(time.Until(request.Expires))
	defer timer.Stop()
	select {
	case <-done:
		result = "closed"
	case <-timer.C:
	case result = <-reply:
	}
	a.Lock()
	if p.Status != "running" || p.Stopping || p.Permission != request {
		result = "closed"
	}
	if time.Now().After(request.Expires) {
		result = "expired"
	}
	p.Permission = nil
	p.permissionReply = nil
	decision := result
	if request.Question && result != "closed" && result != "expired" && result != "deny" {
		decision = "answered"
	}
	p.LastPermission = &permissionDecision{Tool: request.Tool, Decision: decision, At: time.Now().UTC()}
	if p.archive != nil {
		p.archive.Decisions = append(p.archive.Decisions, *p.LastPermission)
		if len(p.archive.Decisions) > 64 {
			p.archive.Decisions = p.archive.Decisions[1:]
		}
		if !p.saved.IsZero() {
			a.checkpoint()
		}
	}
	a.Unlock()
	a.notify()
	return result
}

func (p *proc) decide(c Command) {
	if p.Permission == nil || p.Permission.ID != c.RequestID || time.Now().After(p.Permission.Expires) || !p.Permission.accepts(c.Input) {
		return
	}
	select {
	case p.permissionReply <- c.Input:
	default:
	}
}
