package main

import (
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// Cursors are scoped to a connection. A new connection always starts with
// the full retained output, even if a previous connection dropped mid-write.
type cursors map[string]map[string]int64

func (seen cursors) delta(n Node) Node {
	previous := seen[n.Name]
	current := make(map[string]int64, len(n.Sessions))
	seen[n.Name] = current
	out := n
	out.Sessions = make([]*Session, 0, len(n.Sessions))
	for _, s := range n.Sessions {
		frame := *s
		end := s.Offset + int64(len(s.Output))
		if start := previous[s.ID]; start > s.Offset && start <= end {
			frame.Output = s.Output[start-s.Offset:]
			frame.Offset = start
		}
		current[s.ID] = end
		out.Sessions = append(out.Sessions, &frame)
	}
	return out
}

func mergeOutput(old Node, next Node) {
	for _, s := range next.Sessions {
		for _, prev := range old.Sessions {
			if s.ID != prev.ID || prev.Offset+int64(len(prev.Output)) != s.Offset {
				continue
			}
			if len(s.Output) == 0 {
				s.Output = prev.Output
				s.Offset = prev.Offset
				break
			}
			keep := min(len(prev.Output), max(0, 32768-len(s.Output)))
			s.Offset -= int64(keep)
			s.Output = append(append([]byte(nil), prev.Output[len(prev.Output)-keep:]...), s.Output...)
			break
		}
	}
}

var upgrader = websocket.Upgrader{HandshakeTimeout: 5 * time.Second}

func writeFrame(c *websocket.Conn, v any) error {
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.WriteJSON(v)
}

func dashboard(w http.ResponseWriter, r *http.Request, admin string, snapshot func() (map[string]Node, <-chan struct{})) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(4096)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var key string
	accounts, _ := r.Context().Value(accountContext{}).(*accounts)
	var recheck time.Time
	readErr := c.ReadJSON(&key)
	if readErr != nil || len(admin) < 24 || subtle.ConstantTimeCompare([]byte(key), []byte(admin)) != 1 {
		if readErr == nil && accounts != nil && accounts.role(r.Context(), key) != "" {
			recheck = time.Now().Add(10 * time.Second)
		} else {
			c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4001, "Unauthorized"), time.Now().Add(time.Second))
			return
		}
	}
	c.SetReadDeadline(time.Time{})
	closed := make(chan struct{})
	go func() { defer close(closed); _, _, _ = c.ReadMessage() }()
	ticks := time.NewTicker(2 * time.Second)
	defer ticks.Stop()
	seen := cursors{}
	for {
		if !recheck.IsZero() && time.Now().After(recheck) {
			if accounts.role(r.Context(), key) == "" {
				c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4001, "Session expired"), time.Now().Add(time.Second))
				return
			}
			recheck = time.Now().Add(10 * time.Second)
		}
		nodes, changed := snapshot()
		if nodes == nil {
			return
		}
		for name, n := range nodes {
			nodes[name] = seen.delta(n)
		}
		if writeFrame(c, nodes) != nil {
			return
		}
		select {
		case <-closed:
			return
		case <-changed:
		case <-ticks.C:
		}
	}
}

// Additive capabilities are negotiated in the node report. Bump this version
// only when the stream can no longer be decoded by earlier workers.
const clientProtocol = "1"
const protocolHeader = "X-Synaxis-Protocol"

func supportsProtocol(version string) bool { return version == "" || version == clientProtocol }

func clientStream(w http.ResponseWriter, r *http.Request, accept func(Report) bool, pending func() ([]Command, <-chan struct{})) {
	if !supportsProtocol(r.Header.Get(protocolHeader)) {
		w.Header().Set(protocolHeader, clientProtocol)
		http.Error(w, "Incompatible client protocol", http.StatusUpgradeRequired)
		return
	}
	c, err := upgrader.Upgrade(w, r, http.Header{protocolHeader: {clientProtocol}})
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(8 << 20)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			var report Report
			c.SetReadDeadline(time.Now().Add(7 * time.Second))
			if c.ReadJSON(&report) != nil || !accept(report) {
				return
			}
		}
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		commands, changed := pending()
		if writeFrame(c, commands) != nil {
			return
		}
		select {
		case <-closed:
			return
		case <-changed:
		case <-ticker.C:
		}
	}
}
