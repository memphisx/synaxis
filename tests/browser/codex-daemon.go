//go:build ignore

// Loopback test fixture for the shared Codex daemon protocol.
package main

import (
	"log"
	"net"
	"net/http"
	"os"

	"github.com/gorilla/websocket"
)

const active = "01912345-aaaa-4444-bbbb-123456789012"
const idle = "01912345-aaaa-4444-bbbb-123456789013"

func main() {
	l, err := net.Listen("unix", os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var u websocket.Upgrader
	log.Fatal(http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := u.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			var req struct {
				ID     int
				Method string
				Params struct {
					Cursor            string
					IncludedThreadIds []string
				}
			}
			if c.ReadJSON(&req) != nil {
				return
			}
			var result any
			switch req.Method {
			case "initialize":
				result = map[string]string{"userAgent": "test"}
			case "initialized":
				continue
			case "thread/loaded/list":
				if req.Params.Cursor == "" {
					result = map[string]any{"data": []string{active}, "nextCursor": "next"}
				} else {
					result = map[string]any{"data": []string{idle}}
				}
			case "thread/list":
				if len(req.Params.IncludedThreadIds) != 2 {
					log.Fatal("missing loaded thread filter")
				}
				result = map[string]any{"data": []any{
					map[string]any{"id": active, "status": map[string]any{"type": "active", "activeFlags": []string{"waitingOnApproval"}}, "preview": "private preview"},
					map[string]any{"id": idle, "status": map[string]string{"type": "idle"}, "name": "private title"},
					map[string]any{"id": "01912345-aaaa-4444-bbbb-123456789014", "status": map[string]string{"type": "idle"}},
				}}
			default:
				log.Fatal("unexpected method: ", req.Method)
			}
			if c.WriteJSON(map[string]any{"id": req.ID, "result": result}) != nil {
				return
			}
		}
	})))
}
