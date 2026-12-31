package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStreamReplay(t *testing.T) {
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	srv := httptest.NewServer(hub(admin, map[string]string{"lab": key}))
	defer srv.Close()
	base := "ws" + strings.TrimPrefix(srv.URL, "http")
	dial := func(path, token string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial(base+path, http.Header{"Authorization": {"Bearer " + token}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		t.Cleanup(func() { c.Close() })
		return c
	}
	bad := dial("/events", "")
	bad.WriteJSON(key)
	if _, _, err := bad.ReadMessage(); !websocket.IsCloseError(err, 4001) {
		t.Fatal(err)
	}
	open := func() *websocket.Conn {
		c := dial("/events", "")
		if err := c.WriteJSON(admin); err != nil {
			t.Fatal(err)
		}
		return c
	}
	view := open()
	worker := dial("/stream/lab", key)
	report := func(offset int64, text string) {
		r := Report{Instance: "host", Node: Node{Sessions: []*Session{{ID: "one", Output: []byte(text), Offset: offset}}}}
		r.Machine = &machineInfo{OS: "linux", Arch: "amd64", CPUs: 4, Profiles: map[string][]string{"Codex": {"work"}}}
		if err := worker.WriteJSON(r); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(c *websocket.Conn, offset int64, want string) {
		t.Helper()
		for {
			var nodes map[string]Node
			if err := c.ReadJSON(&nodes); err != nil {
				t.Fatal(err)
			}
			if n := nodes["lab"]; len(n.Sessions) > 0 {
				if n.Machine == nil || n.Machine.CPUs != 4 || strings.Join(n.Machine.Profiles["Codex"], ",") != "work" {
					t.Fatalf("missing machine details: %+v", n.Machine)
				}
				s := n.Sessions[0]
				if len(s.Output) == 0 {
					continue
				}
				if !n.Online || s.Offset != offset || string(s.Output) != want {
					t.Fatalf("%+v %+v", n, s)
				}
				return
			}
		}
	}
	report(0, "hello")
	expect(view, 0, "hello")
	report(5, " world")
	expect(view, 5, " world")
	expect(open(), 0, "hello world")
	req, _ := http.NewRequest("POST", srv.URL+"/api", strings.NewReader(`{"Node":"lab","ID":"one","Action":"stop"}`))
	req.Header.Set("Authorization", "Bearer "+admin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	var commands []Command
	for len(commands) == 0 {
		if err := worker.ReadJSON(&commands); err != nil {
			t.Fatal(err)
		}
	}
	if commands[0].Action != "stop" || commands[0].Seq != 1 {
		t.Fatal(commands)
	}
}

func TestWindowRollover(t *testing.T) {
	old := Node{Sessions: []*Session{{ID: "one", Output: make([]byte, 32768)}}}
	next := Node{Sessions: []*Session{{ID: "one", Offset: 32768, Output: []byte("end")}}}
	seen := cursors{}
	seen.delta(old)
	mergeOutput(old, next)
	if s := next.Sessions[0]; s.Offset != 3 || len(s.Output) != 32768 {
		t.Fatal("bad window")
	}
	if s := seen.delta(next).Sessions[0]; s.Offset != 32768 || string(s.Output) != "end" {
		t.Fatal("bad delta")
	}
	if len(seen.delta(next).Sessions[0].Output) != 0 {
		t.Fatal("duplicated output")
	}
}

func TestWorkerProtocol(t *testing.T) {
	key := strings.Repeat("k", 32)
	srv := httptest.NewServer(hub(strings.Repeat("o", 32), map[string]string{"lab": key}))
	defer srv.Close()
	for _, v := range []string{"", clientProtocol, "999"} {
		h := http.Header{"Authorization": {"Bearer " + key}}
		if v != "" {
			h.Set(protocolHeader, v)
		}
		c, res, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/stream/lab", h)
		if c != nil {
			c.Close()
		}
		if res == nil || res.Header.Get(protocolHeader) != clientProtocol {
			t.Fatal("missing protocol response", err)
		}
		res.Body.Close()
		if v == "999" {
			if err == nil || res.StatusCode != http.StatusUpgradeRequired {
				t.Fatal("incompatible client accepted")
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestBackgroundHostHistory(t *testing.T) {
	start := time.Now()
	h := &hostUsage{Memory: 100, Available: 20, Sampled: start, GPUs: []gpuUsage{{Busy: 10}, {Busy: 99}}}
	rows := recentHost(nil, h)
	if len(rows) != 1 || *rows[0].GPU != 99 || *rows[0].RAM != 80 {
		t.Fatal(rows)
	}
	first := rows
	h.GPUs = nil
	for i := 1; i <= 65; i++ {
		h.Sampled = start.Add(time.Duration(i) * 10 * time.Second)
		rows = recentHost(rows, h)
		rows = recentHost(rows, h)
	}
	if len(rows) != 60 || !rows[0].Stamp.Equal(start.Add(time.Minute)) || rows[59].GPU != nil || *first[0].GPU != 99 {
		t.Fatal(rows)
	}
	h.Sampled = h.Sampled.Add(time.Hour)
	if len(recentHost(rows, h)) != 1 {
		t.Fatal("retained stale readings")
	}
	h.Sampled = start.Add(-time.Hour)
	if len(recentHost(rows, h)) != 1 {
		t.Fatal("retained future readings")
	}
}

// Report before any dashboard exists and disconnect before the first viewer.
func TestOfflineHostReplay(t *testing.T) {
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	srv := httptest.NewServer(hub(admin, map[string]string{"lab": key}))
	defer srv.Close()
	base := "ws" + strings.TrimPrefix(srv.URL, "http")
	worker, _, err := websocket.DefaultDialer.Dial(base+"/stream/lab", http.Header{"Authorization": {"Bearer " + key}})
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	stamp := time.Now().UTC().Add(-10 * time.Second)
	for i, cpu := range []float64{97, 20} {
		h := &hostUsage{Sampled: stamp.Add(time.Duration(i) * 10 * time.Second), CPU: &cpu, GPUs: []gpuUsage{{Busy: 90 - i}}}
		if err := worker.WriteJSON(Report{Instance: "worker", Node: Node{Host: h}}); err != nil {
			t.Fatal(err)
		}
	}
	worker.Close()
	view, _, err := websocket.DefaultDialer.Dial(base+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	view.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := view.WriteJSON(admin); err != nil {
		t.Fatal(err)
	}
	for {
		var nodes map[string]Node
		if err := view.ReadJSON(&nodes); err != nil {
			t.Fatal(err)
		}
		n := nodes["lab"]
		if n.Online || n.Host == nil {
			continue
		}
		r := n.Host.Recent
		if len(r) != 2 || *r[0].CPU != 97 || *r[0].GPU != 90 || *r[1].CPU != 20 {
			t.Fatalf("offline history: %+v", r)
		}
		break
	}
}
