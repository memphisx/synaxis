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
	if err != nil || len(tools.Tools) != 6 {
		t.Fatal(tools, err)
	}
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "propose_task", Arguments: map[string]any{"to": "beta", "description": "Review docs"}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "pending") {
		t.Fatal(result, err)
	}
	result, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "ask_operator", Arguments: map[string]any{"question": "Which build should I review?"}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "question") {
		t.Fatal(result, err)
	}
}
