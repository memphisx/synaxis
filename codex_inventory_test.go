//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCodexInventory(t *testing.T) {
	root := t.TempDir()
	control := filepath.Join(root, "Codex", "work", "app-server-control")
	if err := os.MkdirAll(control, 0700); err != nil {
		t.Fatal(err)
	}
	short, err := os.MkdirTemp("/tmp", "syn-inv-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(short)
	socket := filepath.Join(short, "daemon")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(socket, filepath.Join(control, "app-server-control.sock")); err != nil {
		t.Fatal(err)
	}
	a := agent{root: root, tools: []string{"Codex"}}
	const id = "01912345-aaaa-4444-bbbb-123456789012"
	const other = "01912345-aaaa-4444-bbbb-123456789013"
	var u websocket.Upgrader
	done := make(chan struct{})
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		conn, err := u.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		for _, method := range []string{"initialize", "initialized", "thread/loaded/list", "thread/list"} {
			var req struct {
				ID     int
				Method string
				Params struct{ IncludedThreadIds []string }
			}
			if err := conn.ReadJSON(&req); err != nil || req.Method != method {
				t.Error(method, req.Method, err)
				return
			}
			var result any
			switch method {
			case "initialize":
				result = struct{}{}
			case "initialized":
				continue
			case "thread/loaded/list":
				result = map[string]any{"data": []string{id, id, "bad"}}
			case "thread/list":
				if strings.Join(req.Params.IncludedThreadIds, ",") != id {
					t.Error("unexpected inventory filter")
				}
				result = map[string]any{"data": []any{
					map[string]any{"id": id, "status": map[string]any{"type": "active", "activeFlags": []string{"waitingOnUserInput"}}, "preview": "PRIVATE", "cwd": "/PRIVATE/Harbour", "name": "Fix retries", "updatedAt": 123},
					map[string]any{"id": other, "status": map[string]string{"type": "idle"}},
				}}
			}
			if err := conn.WriteJSON(map[string]any{"id": req.ID, "result": result}); err != nil {
				t.Error(err)
				return
			}
		}
	})}
	go server.Serve(l)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	got := a.codexInventory(ctx)
	if got == nil || len(got.Threads) != 1 || !got.Partial || got.Threads[0] != (codexThread{title: "Fix retries", dir: "/PRIVATE/Harbour", ID: id, Profile: "work", State: "input", Updated: 123}) {
		t.Fatal("unexpected inventory", got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), other) {
		t.Fatal("unrelated metadata escaped")
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("inventory timed out")
	}
	server.Close()
	if got := a.codexInventory(ctx); got != nil {
		t.Fatal("stale inventory after daemon exit")
	}
}

func TestJoinCodexThread(t *testing.T) {
	id := "01912345-aaaa-4444-bbbb-123456789012"
	c := Command{Action: "start", Tool: "Codex", Open: "join", Profile: "work", Conversation: id}
	args, err := runArgs(c, "")
	if err != nil || strings.Join(args, " ") != "--remote unix:// resume "+id || durable(c) {
		t.Fatal("expected a targeted, interactive, non-replayed connection", args, err)
	}
	c.Tool = "Claude Code"
	if c.validOpen() {
		t.Fatal("Codex join allowed on a different provider")
	}
	c.Tool = "Codex"
	c.Conversation = ""
	if c.validOpen() {
		t.Fatal("join must never open a picker")
	}
	inv := &codexInventory{Threads: []codexThread{{ID: id, Profile: "work", title: "Review changes", dir: "/private/example/Harbour"}}}
	if inv.find("other", id) != nil || inv.find("work", id) == nil {
		t.Fatal("thread lookup crossed a profile")
	}
	caption := inv.captions()["work/"+id]
	if caption.Title != "Review changes" || caption.Folder != "Harbour" {
		t.Fatal(caption)
	}
	payload, _ := json.Marshal(Node{LoadedCodex: inv})
	if strings.Contains(string(payload), "Review changes") || strings.Contains(string(payload), "Harbour") {
		t.Fatal("caption leaked into shared snapshots")
	}
}
