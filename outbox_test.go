package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestartPendingCommands(t *testing.T) {
	dir := t.TempDir()
	key, admin := strings.Repeat("k", 24), strings.Repeat("a", 24)
	keys := map[string]string{"desk": key}
	var serve func(string, string, string) string
	restart := func() {
		h, err := openHistory(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		handler := hubWithHistory(admin, keys, h)
		serve = func(path, k, data string) string {
			r := httptest.NewRequest("POST", path, strings.NewReader(data))
			r.Header.Set("Authorization", "Bearer "+k)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			return w.Body.String()
		}
	}
	sync := func(report string) []Command {
		var cmds []Command
		if err := json.Unmarshal([]byte(serve("/sync/desk", key, report)), &cmds); err != nil {
			t.Fatal(err)
		}
		return cmds
	}
	restart()
	sync(`{"Instance":"agent","CanTimeRuns":true}`)
	id := serve("/api", admin, `{"Node":"desk","Tool":"Codex","Profile":"work","Action":"start","TimeoutMinutes":15}`)
	serve("/api", admin, `{"Node":"desk","ID":"other","Action":"input","Input":"never-store"}`)
	serve("/api", admin, `{"Node":"desk","ID":"other","Action":"stop","Input":"never-store"}`)
	data, err := os.ReadFile(filepath.Join(dir, ".outbox-desk.json"))
	if err != nil || strings.Contains(string(data), "never-store") {
		t.Fatal("invalid persisted command queue", err)
	}
	restart()
	commands := sync(`{"Instance":"agent"}`)
	if len(commands) != 2 || commands[0].ID != id || commands[0].TimeoutMinutes != 15 || commands[1].Seq != 3 {
		t.Fatal(commands)
	}
	restart()
	if c := sync(`{"Instance":"agent","Ack":1}`); len(c) != 1 || c[0].Action != "stop" {
		t.Fatal(c)
	}
	restart()
	if len(sync(`{"Instance":"agent","Ack":3}`)) != 0 {
		t.Fatal("replayed acknowledged stop")
	}
	serve("/api", admin, `{"Node":"desk","Tool":"Codex","Profile":"work","Action":"start"}`)
	restart()
	if len(sync(`{"Instance":"new-agent"}`)) != 0 {
		t.Fatal("replayed to a different process")
	}
	if durable(Command{Action: "start", OneShot: &runOptions{}, Input: "private"}) {
		t.Fatal("standalone prompts must not persist")
	}
}
