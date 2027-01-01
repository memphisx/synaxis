//go:build !controlplane

package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestClaudeJSONCommands(t *testing.T) {
	c := Command{Tool: "Claude Code", Input: "/project:check file", OneShot: &runOptions{}}
	args, err := runArgs(c, "")
	if err != nil || args[len(args)-1] != c.Input {
		t.Fatal(args, err)
	}
	c.Input = "/tmp/source/file"
	args, err = runArgs(c, "")
	if err != nil || args[len(args)-1] != "Task:\n"+c.Input {
		t.Fatal(args, err)
	}
	var u usageReader
	u.read(c.Tool, []byte(`{"type":"system","subtype":"init","model":"demo","slash_commands":["project:check","exit"],"terminal_slash_commands":["exit"]}
{"type":"assistant","message":{"usage":{"input_tokens":11,"cache_creation_input_tokens":12,"cache_read_input_tokens":1}}}
{"type":"system","subtype":"task_started","task_id":"task","description":"Testing","is_backgrounded":true}
`), false)
	before := u.chat.snapshot()
	u.read(c.Tool, []byte(`{"type":"assistant","context_usage":{"total_tokens":40,"raw_max_tokens":200}}
{"type":"assistant","parent_tool_use_id":"child","message":{"usage":{"input_tokens":1}}}
{"type":"system","subtype":"task_progress","task_id":"task","usage":{"total_tokens":23}}
{"type":"result","modelUsage":{"demo":{"contextWindow":1000,"maxOutputTokens":16}}}
`), true)
	if strings.Join(before.Commands, ",") != "project:check" || before.Used != 24 || !before.Estimated || len(before.Jobs) != 1 || before.Jobs[0].Usage.Tokens != 0 {
		t.Fatalf("%+v", before)
	}
	if u.chat.Used != 40 || u.chat.Window != 200 || u.chat.Estimated || u.chat.MaxOutput != 16 || u.chat.Jobs[0].Usage.Tokens != 23 {
		t.Fatal(u.chat)
	}
	u.read(c.Tool, []byte(`{"type":"system","subtype":"background_tasks_changed","tasks":[]}`), true)
	if len(u.chat.Jobs) != 0 {
		t.Fatal(u.chat)
	}
}
func TestChatModel(t *testing.T) {
	s := Session{ID: "old", Tool: "Claude Code", Status: "exited", CanContinue: true, OneShot: &runOptions{Model: "old", Review: true}}
	model := "opus"
	c := Command{Input: "hello", Parent: s.ID, NextModel: &model}
	for range 2 {
		next, ok := s.followUp(c)
		if !ok || next.OneShot.Model != "opus" || !next.OneShot.Review || s.OneShot.Model != "old" {
			t.Fatal(next)
		}
		c = next
	}
	model = "--invalid"
	if _, ok := s.followUp(c); ok {
		t.Fatal("invalid model")
	}
}
func TestCodexCommands(t *testing.T) {
	const id = "01912345-aaaa-4444-bbbb-123456789012"
	const start = `{"id":1,"result":{}}
{"id":2,"result":{"thread":{"id":"` + id + `"}}}
`
	const end = `{"method":"turn/completed","params":{"threadId":"` + id + `","turn":{"id":"t","status":"completed"}}}
`
	const skills = `{"id":3,"result":{"data":[{"skills":[{"name":"check","enabled":true,"path":"/private"}]}]}}
`
	for _, tc := range []struct{ input, method, reply string }{
		{"/review", "review/start", `{"id":3,"result":{"turn":{"id":"t"}}}` + "\n" + end},
		{"/compact", "thread/compact/start", `{"id":3,"result":{}}
{"method":"turn/started","params":{"threadId":"` + id + `","turn":{"id":"t"}}}
` + end},
		{"/skills", "skills/list", skills},
		{"/unknown", "skills/list", skills},
		{"/check files", `"type":"skill"`, skills + `{"id":4,"result":{"turn":{"id":"t"}}}` + "\n" + end},
	} {
		var in, out bytes.Buffer
		if !runCodexTurn(strings.NewReader(start+tc.reply), &in, &out, Command{Input: tc.input, OneShot: &runOptions{Native: true}}, id, nil, nil) || !strings.Contains(in.String(), tc.method) || strings.Contains(out.String(), "/private") || strings.Contains(in.String(), "turn/start") != (tc.input == "/check files") {
			t.Fatal(tc.input, in.String(), out.String())
		}
	}
}
func TestHermesCommands(t *testing.T) {
	var in, out bytes.Buffer
	ok := runHermesACP(strings.NewReader(`{"id":1,"result":{"protocolVersion":1}}
{"method":"session/update","params":{"sessionId":"01912345-aaaa-4444-bbbb-123456789012","update":{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"compress"}]}}}
{"id":2,"result":{"sessionId":"01912345-aaaa-4444-bbbb-123456789012"}}
{"id":3,"result":{"stopReason":"end_turn"}}
`), &in, &out, Command{Input: "/compress"}, "", nil, func() {})
	var u usageReader
	u.read("Hermes", out.Bytes(), true)
	if !ok || strings.Join(u.chat.Commands, ",") != "compress" || !strings.Contains(in.String(), `"text":"/compress"`) {
		t.Fatal(in.String(), out.String())
	}
}

func TestUsageReportLimits(t *testing.T) {
	var r usageReader
	reset := time.Now().Add(time.Hour).Format(time.RFC3339)
	r.read("Claude Code", []byte(`{"type":"assistant","usage_report":{"rate_limits":{"limits":[{"kind":"session","percent":32.7,"resets_at":"`+reset+`"},{"kind":"weekly_scoped","scope":{"model":{"display_name":"Claude Opus"}},"percent":19,"resets_at":"`+reset+`"}]}}}`), true)
	if r.limits["5h"].Used != 33 || r.limits["7d Opus"].Used != 19 {
		t.Fatal(r.limits)
	}
}

func TestCommandUpgradeGuard(t *testing.T) {
	c := Command{Tool: "Codex", OneShot: &runOptions{Native: true}, Input: "/review"}
	if c.commandError(false) == "" || c.commandError(true) != "" {
		t.Fatal("worker capabilities")
	}
	c.Image = "attached"
	if c.commandError(true) == "" {
		t.Fatal("command lost attachment")
	}
}
