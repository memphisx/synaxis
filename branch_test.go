//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClaudeBranchArgs(t *testing.T) {
	opts, ok := parseOptions("Claude Code", "  --fork-session    resume independently")
	if !ok || !opts.ForkSession {
		t.Fatal("missing advertised flag")
	}
	const id = "01912345-aaaa-4444-bbbb-123456789012"
	const point = "01912345-aaaa-4444-bbbb-123456789013"
	source := Session{ID: "parent", Tool: "Claude Code", Profile: "default", CanContinue: true, OneShot: &runOptions{}, Status: "exited"}
	req := Command{Parent: source.ID, ForkAt: point, Input: "next"}
	next, ok := source.followUp(req)
	if !ok || next.ForkAt != point {
		t.Fatal("lost fork point")
	}
	args, err := runArgs(next, id)
	if err != nil || !slices.Equal(args, []string{"--print", "--resume", id, "--fork-session", "--resume-session-at", point, "--verbose", "--output-format", "stream-json", "--", "Task:\nnext"}) {
		t.Fatal(args, err)
	}
	req.ForkAt = "latest"
	if _, ok = source.followUp(req); ok {
		t.Fatal("accepted an invalid Claude message")
	}
	req.ForkAt = point
	req.Input = "/new"
	if _, ok = source.followUp(req); ok {
		t.Fatal("accepted a command as branch prompt")
	}
}

func TestHermesBranchNegotiation(t *testing.T) {
	const parent = "01912345-aaaa-4444-bbbb-123456789012"
	const child = "01912345-aaaa-4444-bbbb-123456789013"
	for _, tc := range []struct {
		cap, id string
		ok      bool
	}{
		{`{"sessionCapabilities":{"fork":{}}}`, child, true},
		{`{"sessionCapabilities":{"fork":{}}}`, parent, false},
		{`{"loadSession":true}`, child, false},
	} {
		var in, out bytes.Buffer
		raw := `{"id":1,"result":{"protocolVersion":1,"agentCapabilities":` + tc.cap + `}}
{"id":2,"result":{"sessionId":"` + tc.id + `"}}
{"id":3,"result":{"stopReason":"end_turn"}}
`
		ok := runHermesACP(strings.NewReader(raw), &in, &out, Command{Input: "hello", ForkAt: "latest"}, parent, nil, func() {})
		if ok != tc.ok || strings.Contains(in.String(), "session/prompt") != ok || strings.Contains(in.String(), "session/load") {
			t.Fatal(in.String(), out.String())
		}
		if ok {
			var usage usageReader
			usage.read("Hermes", out.Bytes(), true)
			if !usage.chat.CanFork || usage.thread != child || !strings.Contains(in.String(), "session/fork") {
				t.Fatal(in.String(), out.String())
			}
		}
	}
}

func TestAPIBranchCopiesContext(t *testing.T) {
	a := agent{apiProfiles: map[string]apiProfile{"default": {Model: "fixture"}}}
	parent := proc{messages: []apiMessage{{"user", "first"}, {"assistant", "answer"}}}
	var child proc
	reader, err := a.prepareAPI(Command{Profile: "default", Input: "next", ForkAt: "latest"}, &child, &parent, "original")
	if err != nil {
		t.Fatal(err)
	}
	var turn apiTurn
	if json.NewDecoder(reader).Decode(&turn) != nil || !threadID.MatchString(turn.Thread) || len(turn.History) != 3 || turn.History[1].Content != "answer" || len(parent.messages) != 2 {
		t.Fatal("branch did not retain an independent copy")
	}
}

// Exercise the real CLI without using a configured profile or live model.
func TestInstalledClaudeBranch(t *testing.T) {
	if os.Getenv("SYNAXIS_TEST_CLAUDE") != "1" {
		t.Skip("requires installed Claude Code with bare mode")
	}
	requests := make(chan string, 12)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case requests <- string(body):
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, part := range []string{
			`{"type":"message_start","message":{"id":"msg_fixture","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[],"stop_reason":null,"usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"fixture answer"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"input_tokens":5,"output_tokens":3}}`,
			`{"type":"message_stop"}`,
		} {
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", strings.Split(part, "\"")[3], part)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	turn := func(input, parent, point string) (string, string) {
		t.Helper()
		args, err := runArgs(Command{Tool: "Claude Code", Input: input, OneShot: &runOptions{}, ForkAt: point}, parent)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "claude", append([]string{"--bare", "--strict-mcp-config"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "ANTHROPIC_BASE_URL=" + srv.URL, "ANTHROPIC_API_KEY=fixture", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
		raw, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range bytes.Split(raw, []byte("\n")) {
			var e struct {
				Type, UUID string
				Session    string `json:"session_id"`
			}
			if json.Unmarshal(line, &e) == nil && e.Type == "assistant" && threadID.MatchString(e.UUID) && threadID.MatchString(e.Session) {
				return e.Session, e.UUID
			}
		}
		t.Fatal("missing assistant message ID")
		return "", ""
	}
	original, point := turn("fixture-included", "", "")
	turn("fixture-excluded", original, "")
	child, _ := turn("fixture-new-branch", original, point)
	if child == original {
		t.Fatal("reused original thread")
	}
	for len(requests) > 0 {
		request := <-requests
		if strings.Contains(request, "fixture-new-branch") && strings.Contains(request, "fixture-included") && !strings.Contains(request, "fixture-excluded") {
			return
		}
	}
	t.Fatal("branch did not isolate the selected prefix")
}
