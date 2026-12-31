//go:build !controlplane

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPBridge(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	keys := map[string]string{"alpha": strings.Repeat("a", 24), "beta": strings.Repeat("b", 24)}
	b, err := openBoard(t.TempDir(), keys)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	b.register(mux, strings.Repeat("o", 24))
	h, _ := openHistory("", keys)
	mux.Handle("/", hubWithBoard(strings.Repeat("o", 24), keys, h, b))
	host := httptest.NewServer(mux)
	defer host.Close()
	server := taskBridge{host.URL + "/tasks/alpha", keys["alpha"]}.server()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 11 {
		t.Fatal(tools, err)
	}
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_agents", Arguments: map[string]any{}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "beta") {
		t.Fatal(result, err)
	}
	result, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "propose_task", Arguments: map[string]any{"to": "beta", "description": "Review docs"}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "pending") {
		t.Fatal(result, err)
	}
	result, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "ask_operator", Arguments: map[string]any{"question": "Which build should I review?"}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "question") {
		t.Fatal(result, err)
	}
}

func TestAgentDirectoryScope(t *testing.T) {
	keys := map[string]string{"source": strings.Repeat("a", 24), "worker": strings.Repeat("b", 24), "away": strings.Repeat("c", 24)}
	h, _ := openHistory("", keys)
	b, _ := openBoard("", keys)
	peers := map[string]*peer{
		"worker":     {Node: Node{Seen: time.Now(), Tools: []string{"Codex", "Shell", "Hermes"}, TaskTools: []string{"Codex", "Shell"}, Sessions: []*Session{{Status: "running", Profile: "sensitive"}, {Status: "exited"}}}, queue: []Command{{Action: "start"}, {Action: "input"}}},
		"not-shared": {Node: Node{Seen: time.Now()}},
		"away":       {Node: Node{Seen: time.Now().Add(-time.Minute), Tools: []string{"Codex"}, TaskTools: []string{"Codex"}}},
	}
	mux := newHub("", keys, h, b, peers, map[string]time.Time{}).handler
	for _, key := range []string{"", keys["worker"], keys["source"]} {
		req := httptest.NewRequest("GET", "/tasks/source/agents", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if key != keys["source"] {
			if w.Code != 401 {
				t.Fatal(w.Code)
			}
			continue
		}
		const want = `{"Agents":[{"Client":"away","Online":false,"Harnesses":[],"Running":0,"Available":0},{"Client":"worker","Online":true,"Harnesses":["Codex"],"Running":1,"Available":10}]}`
		if strings.TrimSpace(w.Body.String()) != want {
			t.Fatal(w.Body.String())
		}
	}
}
