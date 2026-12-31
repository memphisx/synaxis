//go:build !controlplane

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestUsageReader(t *testing.T) {
	var r usageReader
	event := `{"type":"turn.completed","usage":{"input_tokens":120,"output_tokens":34,"cached_input_tokens":0}}`
	stream := strings.Repeat(" ", usageLineLimit+1) + event + "\n" + event + "\r\n" + strings.Repeat("x", 40000) + "\n" + event
	for len(stream) > 0 {
		n := min(len(stream), 13)
		r.read("Codex", []byte(stream[:n]), n == len(stream))
		stream = stream[n:]
	}
	u := r.totals
	if *u.Input != 240 || *u.Output != 68 || *u.Cached != 0 || u.USD != nil {
		t.Fatal(u)
	}
}
func TestClaudeUsage(t *testing.T) {
	var r usageReader
	result := []byte(`{"type":"result","usage":{"input_tokens":-1,"output_tokens":7,"cache_read_input_tokens":3,"cache_creation_input_tokens":5},"total_cost_usd":0.025}`)
	r.read("Claude Code", result, true)
	r.read("Claude Code", result, true)
	u := r.totals
	if u.Input != nil || *u.Output != 7 || *u.Cached != 3 || *u.CacheWrite != 5 || *u.USD != 0.025 {
		t.Fatal(u)
	}
}

func TestProviderDiagnostics(t *testing.T) {
	for message, want := range map[string]string{"model_not_found": "model", "overloaded_error": "overloaded", "streamDisconnected": "network", "error_max_turns": "budget", "rate_limit_error": "rate", "invalid_api_key": "auth", "quota exceeded": "quota", "context_length_exceeded": "context"} {
		var r usageReader
		r.read("Codex", []byte(`{"type":"item.completed","message":"`+message+`"}`+"\n"), false)
		if r.issue != "" {
			t.Fatal("ordinary output classified")
		}
		line := `{"type":"turn.failed","error":{"message":"` + message + `"}}` + "\n"
		r.read("Codex", []byte(line[:9]), false)
		r.read("Codex", []byte(line[9:]), false)
		if r.issue != want || !knownIssue(r.issue) {
			t.Fatal(message, r.issue)
		}
		r.read("Codex", []byte(`{"type":"turn.completed"}`), true)
		if r.issue != "" {
			t.Fatal("recovered error")
		}
	}
	var r usageReader
	r.read("Claude Code", []byte(strings.Repeat("{\"type\":\"error\"}\n", 3)), true)
	if r.issue != "repeated" {
		t.Fatal("missing repeated error label")
	}
}

func TestClaudeTurnLimit(t *testing.T) {
	var r usageReader
	r.read("Claude Code", []byte(`{"type":"result","subtype":"error_max_turns","is_error":true}`), true)
	if r.issue != "budget" {
		t.Fatal(r.issue)
	}
}

func TestClaudeQuotaScopeAndExpiry(t *testing.T) {
	now := time.Now().UTC()
	var r usageReader
	for _, f := range []string{"0.652", "2", "null"} {
		line := fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"five_hour","resetsAt":%d,"utilization":%s}}`, now.Add(time.Hour).Unix(), f)
		r.read("Claude Code", []byte(line), true)
	}
	a := agent{jobs: []*proc{{Session: &Session{Tool: "Claude Code", Profile: "test"}, limits: r.limits}}}
	windows := a.claudeWindows("test", now)
	if len(windows) != 1 || windows[0].Used != 65 || windows[0].Observed.IsZero() || windows[0].Label != "5h" {
		t.Fatal(windows)
	}
	if len(a.claudeWindows("other", now)) != 0 || len(a.claudeWindows("test", now.Add(time.Hour))) != 0 {
		t.Fatal("wrong profile or expired quota")
	}
}
