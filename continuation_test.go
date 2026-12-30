//go:build !controlplane

package main

import (
	"slices"
	"testing"
)

func TestStructuredContinuation(t *testing.T) {
	const uuid = "01912345-aaaa-4444-bbbb-123456789012"
	for _, tc := range []struct {
		tool, event string
		args        []string
	}{
		{"Claude Code", `{"type":"system","subtype":"init","session_id":"` + uuid + `"}`, []string{"--print", "--resume", uuid, "--verbose", "--output-format", "stream-json", "--model", "model", "--effort", "high", "--", "Task:\nnext"}},
		{"Codex", `{"type":"thread.started","thread_id":"` + uuid + `"}`, []string{"exec", "resume", "--json", "--model", "model", "--effort", "high", "--", uuid, "Task:\nnext"}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			var stream usageReader
			stream.read(tc.tool, []byte(`{"type":"thread.started","thread_id":"--last"}`+"\n"+tc.event[:7]), false)
			stream.read(tc.tool, []byte(tc.event[7:]+"\r\n"), true)
			if stream.thread != uuid {
				t.Fatal(stream.thread)
			}
			source := Session{Tool: tc.tool, ID: "first", Status: "exited", Profile: "work", WorkDir: "/project", CanContinue: true, OneShot: &runOptions{Model: "model", Effort: "high"}}
			request := Command{Parent: "first", Profile: "other", WorkDir: "/other", Tool: "Shell", Input: "next"}
			next, ok := source.followUp(request)
			if !ok || next.Tool != source.Tool || next.Profile != "work" || next.WorkDir != "/project" || next.OneShot != source.OneShot || durable(next) {
				t.Fatal(next)
			}
			args, err := runArgs(next, stream.thread)
			if err != nil || !slices.Equal(args, tc.args) {
				t.Fatal(args, err)
			}
			if _, err = runArgs(next, "--last"); err == nil {
				t.Fatal("accepted invalid thread")
			}
			for _, bad := range []Command{{Parent: "missing", Input: "next"}, {Parent: "first", Input: "next", TaskID: "task"}, {Parent: "first"}} {
				if _, ok := source.followUp(bad); ok {
					t.Fatal("invalid continuation")
				}
			}
			source.CanContinue = false
			if _, ok := source.followUp(request); ok {
				t.Fatal("reused an earlier turn")
			}
		})
	}
}
