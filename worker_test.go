//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTerminal(t *testing.T) {
	a := agent{root: t.TempDir()}
	c := Command{Action: "start", Tool: "Shell", Profile: "work", ID: "demo"}
	a.apply(c)
	if len(a.jobs) != 0 {
		t.Fatal("shell enabled")
	}
	a.tools = []string{"Shell"}
	a.apply(c)
	a.apply(Command{ID: c.ID, Action: "input", Input: "echo $HOME; exit\r"})
	for i := 0; i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		a.Lock()
		p := a.jobs[0]
		if p.Status != "running" {
			defer a.Unlock()
			if p.Status != "exited" || !bytes.Contains(p.Output, []byte(a.root+"/Shell/work")) {
				t.Fatalf("%s %q", p.Status, p.Output)
			}
			return
		}
		a.Unlock()
	}
	a.apply(Command{ID: c.ID, Action: "stop"})
	t.Fatal("terminal timeout")
}

func TestClientResendsWindowAfterReconnect(t *testing.T) {
	key := strings.Repeat("k", 24)
	a := agent{dirty: make(chan struct{}, 1), jobs: []*proc{{Session: &Session{ID: "one", Output: []byte("old")}}}}
	rep := Report{Instance: "worker", Node: Node{Name: "lab"}}
	for i := 0; i < 2; i++ {
		server := httptest.NewServer(hub(strings.Repeat("a", 24), map[string]string{"lab": key}))
		base := "ws" + strings.TrimPrefix(server.URL, "http")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stopped := make(chan error, 1)
		go func() { stopped <- a.stream(ctx, base+"/stream/lab", key, &rep) }()
		view, _, err := websocket.DefaultDialer.Dial(base+"/events", http.Header{})
		if err != nil {
			t.Fatal(err)
		}
		view.SetReadDeadline(time.Now().Add(4 * time.Second))
		if err := view.WriteJSON(strings.Repeat("a", 24)); err != nil {
			t.Fatal(err)
		}
		read := func(want string) {
			t.Helper()
			for {
				var nodes map[string]Node
				if err := view.ReadJSON(&nodes); err != nil {
					t.Fatal(err)
				}
				if sessions := nodes["lab"].Sessions; len(sessions) > 0 && len(sessions[0].Output) > 0 {
					if got := string(sessions[0].Output); got != want {
						t.Fatalf("want %q, got %q", want, got)
					}
					return
				}
			}
		}
		if i == 0 {
			read("old")
			a.Lock()
			a.jobs[0].Output = append(a.jobs[0].Output, []byte("new")...)
			a.notify()
			a.Unlock()
			read("new")
		} else {
			read("oldnew")
		}
		cancel()
		if err := <-stopped; err != context.Canceled {
			t.Fatal(err)
		}
		view.Close()
		server.Close()
	}
}
