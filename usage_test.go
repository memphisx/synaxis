//go:build !controlplane

package main

import (
	"strings"
	"testing"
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
