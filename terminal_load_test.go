package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Opt in only with a fresh, disposable database supplied by the failover script.
func TestTerminalLoad(t *testing.T) {
	dsn := os.Getenv("SYNAXIS_LOAD_POSTGRES")
	if dsn == "" {
		t.Skip("needs disposable load database")
	}
	duration, err := time.ParseDuration(os.Getenv("SYNAXIS_LOAD_DURATION"))
	if err != nil || duration < time.Second || duration > 30*time.Minute {
		t.Fatal("duration must be 1s to 30m")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const admin = "load-test-admin-123456789"
	const key = "load-test-worker-123456789"
	dial := func(path string) *websocket.Conn {
		p, err := openPool(ctx, dsn, admin, admin, map[string]string{"desk": key}, nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.db.Close() })
		server := httptest.NewServer(p.routes())
		t.Cleanup(server.Close)
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path, http.Header{"Authorization": {"Bearer " + key}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if path == "/events" {
			if err := c.WriteJSON(admin); err != nil {
				t.Fatal(err)
			}
		}
		return c
	}
	worker := dial("/stream/desk")
	viewers := []*websocket.Conn{dial("/events"), dial("/events")}
	go func() {
		for {
			if _, _, err := worker.ReadMessage(); err != nil {
				return
			}
		}
	}()
	const size = 4096
	const count = 8
	start := time.Now()
	var latency []time.Duration
	for time.Since(start) < duration {
		tick := time.Now()
		r := Report{Instance: "load"}
		for i := range count {
			r.Sessions = append(r.Sessions, &Session{ID: fmt.Sprintf("job%d", i), Status: "running", Tool: "Codex", Profile: "fixture", Offset: int64(len(latency) * size), Output: bytes.Repeat([]byte{byte(i + len(latency))}, size)})
		}
		worker.SetWriteDeadline(tick.Add(5 * time.Second))
		if err := worker.WriteJSON(r); err != nil {
			t.Fatal(err)
		}
		for _, view := range viewers {
			view.SetReadDeadline(tick.Add(5 * time.Second))
			for {
				var frame map[string]Node
				if err := view.ReadJSON(&frame); err != nil {
					t.Fatal(err)
				}
				sessions := frame["desk"].Sessions
				if len(sessions) == 0 || len(sessions[0].Output) == 0 {
					continue
				}
				if len(sessions) != count {
					t.Fatal("missing sessions")
				}
				for i, s := range sessions {
					want := r.Sessions[i]
					if s.ID != want.ID || s.Offset != want.Offset || !bytes.Equal(want.Output, s.Output) {
						t.Fatalf("unexpected session %s offset %d length %d, batch %d", s.ID, s.Offset, len(s.Output), len(latency))
					}
				}
				break
			}
		}
		latency = append(latency, time.Since(tick))
	}
	elapsed := time.Since(start)
	slices.Sort(latency)
	t.Logf("%d batches over %s, %d sessions, %d viewers, %.2f MiB/s input, p50 %s p95 %s max %s", len(latency), elapsed, count, len(viewers), float64(len(latency)*size*count)/(1<<20)/elapsed.Seconds(), latency[len(latency)/2], latency[len(latency)*95/100], latency[len(latency)-1])
}
