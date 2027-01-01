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
	"strings"
	"testing"
	"time"
)

func TestNativeTurn(t *testing.T) {
	const id = "01912345-aaaa-4444-bbbb-123456789012"
	const events = `{"id":1,"result":{}}
{"id":2,"result":{"thread":{"id":"THREAD","turns":["private"]}}}
{"id":3,"result":{"turn":{"id":"turn"}}}
{"method":"item/agentMessage/delta","params":{"threadId":"other","turnId":"turn","itemId":"a","delta":"private"}}
{"method":"item/agentMessage/delta","params":{"threadId":"THREAD","turnId":"turn","itemId":"a","delta":"Hi"}}
{"method":"item/completed","params":{"threadId":"THREAD","turnId":"turn","item":{"type":"reasoning","content":["private"],"summary":["Checked"]}}}
{"id":9,"method":"item/commandExecution/requestApproval","params":{"threadId":"THREAD","turnId":"turn","itemId":"c","command":"date"}}
{"id":10,"method":"item/fileChange/requestApproval","params":{"threadId":"THREAD","turnId":"turn","itemId":"absent"}}
{"method":"thread/tokenUsage/updated","params":{"threadId":"THREAD","turnId":"turn","tokenUsage":{"total":{"totalTokens":100},"last":{"totalTokens":20,"inputTokens":15,"outputTokens":5},"modelContextWindow":40}}}
{"method":"turn/completed","params":{"threadId":"THREAD","turn":{"id":"turn","status":"completed"}}}
`
	stream := strings.ReplaceAll(events, "THREAD", id)
	for _, review := range []bool{true, false} {
		var in, out bytes.Buffer
		cmd := Command{Tool: "Codex", Input: "hello", OneShot: &runOptions{Native: true, Review: review}}
		args, err := clientArgs(cmd, id, false, "")
		if err != nil || strings.Join(args, " ") != "app-server --listen stdio://" {
			t.Fatal(args, err)
		}
		asked := false
		if !runCodexTurn(strings.NewReader(stream), &in, &out, cmd, id, func(r hookRequest) bool { asked = true; return r.Tool == "CodexCommand" }, nil) {
			t.Fatal("turn failed")
		}
		if asked != review || strings.Contains(in.String(), "accept") != review || !strings.Contains(in.String(), "decline") || !strings.Contains(in.String(), "thread/resume") {
			t.Fatal(in.String())
		}
		if strings.Contains(out.String(), "private") {
			t.Fatal("leaked unrelated fields")
		}
		for _, want := range []string{"agent.delta", "Checked", `"input_tokens":15`, "context.updated"} {
			if !strings.Contains(out.String(), want) {
				t.Fatal(out.String())
			}
		}
		for _, bad := range []string{strings.Replace(stream, id, "bad", 1), strings.Replace(stream, `"status":"completed"`, `"status":"failed"`, 1)} {
			if runCodexTurn(strings.NewReader(bad), io.Discard, io.Discard, cmd, id, nil, nil) {
				t.Fatal("accepted invalid turn")
			}
		}
	}
}

func TestLocalCodexProvider(t *testing.T) {
	if os.Getenv("SYNAXIS_TEST_CODEX") != "1" {
		t.Skip("requires installed Codex")
	}
	picture := testImage(t)
	received := make(chan bool, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.NotFound(w, r)
			return
		}
		data, _ := io.ReadAll(r.Body)
		select {
		case received <- bytes.Contains(data, []byte(picture)):
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, line := range []string{
			`{"type":"response.created","response":{"id":"r_demo"}}`,
			`{"type":"response.output_item.added","item":{"type":"message","id":"msg_01","role":"assistant","content":[]}}`,
			`{"type":"response.output_text.delta","delta":"Hello world","item_id":"msg_01","output_index":0,"content_index":0}`,
			`{"type":"response.output_item.done","item":{"type":"message","id":"msg_01","role":"assistant","content":[{"type":"output_text","text":"Hello world"}]}}`,
			`{"type":"response.completed","response":{"id":"r_demo","usage":{"input_tokens":12,"output_tokens":5,"total_tokens":17}}}`,
		} {
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", strings.Split(line, "\"")[3], line)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	config := fmt.Sprintf(`model_provider = "fixture"
model = "local"
sandbox_mode = "read-only"
[model_providers.fixture]
name = "Fixture"
base_url = "%s/v1"
wire_api = "responses"
requires_openai_auth = false
`, srv.URL)
	if err := os.WriteFile(dir+"/config.toml", []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var thread, firstTurn string
	for i, input := range []string{"hello", "hello", "/skills", "/rename fixture", "/models", "/hooks", "/permissions", "/experimental", "/fork", "/skills", "selected"} {
		if input == "selected" {
			input = "/fork " + firstTurn
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "codex", "app-server", "--listen", "stdio://")
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "CODEX_HOME=" + dir, "PATH=" + os.Getenv("PATH")}
		a := &agent{}
		photo := ""
		if i == 0 {
			photo = picture
		}
		read, res, err := a.startCodexTurn(cmd, &proc{}, Command{Image: photo, Tool: "Codex", WorkDir: dir, Input: input, OneShot: &runOptions{Native: true}}, thread)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(read)
		read.Close()
		var usage usageReader
		usage.read("Codex", b, true)
		if i == 0 {
			for _, line := range bytes.Split(b, []byte("\n")) {
				var event struct {
					ID string `json:"turn_id"`
				}
				if json.Unmarshal(line, &event) == nil && event.ID != "" {
					firstTurn = event.ID
				}
			}
			if !threadID.MatchString(firstTurn) {
				t.Fatalf("missing turn id %q", firstTurn)
			}
		}
		if i >= 2 {
			if err != nil || finishCodex(res) != nil || !bytes.Contains(b, []byte("item.completed")) || (usage.thread != thread) != strings.HasPrefix(input, "/fork") {
				t.Fatalf("%s: %s %v", input, b, err)
			}
			thread = usage.thread
			continue
		}
		if err != nil || finishCodex(res) != nil || !bytes.Contains(b, []byte("agent.delta")) || !bytes.Contains(b, []byte(`"input_tokens":12`)) || usage.thread == "" {
			t.Fatalf("turn %d: %s %v", i, b, err)
		}
		if i == 0 && (!<-received || bytes.Contains(b, []byte(picture))) {
			t.Fatal("image routing")
		}
		thread = usage.thread
	}
}

func TestCodexRedactsProviderError(t *testing.T) {
	var out bytes.Buffer
	msg := `{"id":1,"error":{"message":"token expired private details"}}`
	if runCodexTurn(strings.NewReader(msg), io.Discard, &out, Command{}, "", nil, nil) {
		t.Fatal("completed after error")
	}
	var r usageReader
	r.read("Codex", out.Bytes(), true)
	if r.issue != "auth" || strings.Contains(out.String(), "private") {
		t.Fatal(out.String())
	}
}

func TestCodexStatusBeforeDisconnect(t *testing.T) {
	for status, expected := range map[string]string{"401": "auth", "429": "rate", "502": "network"} {
		var out bytes.Buffer
		msg := `{"id":1,"error":{"message":"private", "codexErrorInfo":{"streamDisconnected":{"httpStatusCode":` + status + `}}}}`
		runCodexTurn(strings.NewReader(msg), io.Discard, &out, Command{}, "", nil, nil)
		var r usageReader
		r.read("Codex", out.Bytes(), true)
		if r.issue != expected || strings.Contains(out.String(), "private") || !strings.Contains(out.String(), status) {
			t.Fatal(out.String(), r.issue)
		}
	}
}
