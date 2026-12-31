//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type daemonClient struct {
	conn *websocket.Conn
	seq  int
}

// Use only the read-only inventory methods. No thread/resume, event subscription,
// turn requests, authentication tokens, or transcript persistence.
func (d *daemonClient) call(method string, params any, result any) error {
	d.seq++
	if err := d.conn.WriteJSON(map[string]any{"id": d.seq, "method": method, "params": params}); err != nil {
		return err
	}
	for {
		var reply struct {
			ID     int
			Method string
			Result json.RawMessage
		}
		if err := d.conn.ReadJSON(&reply); err != nil {
			return err
		}
		if reply.Method != "" || reply.ID != d.seq {
			continue
		}
		if len(reply.Result) == 0 {
			return errors.New("Codex inventory request failed")
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(reply.Result, result)
	}
}

type daemonThread struct {
	Name, Cwd string
	ID        string
	UpdatedAt int64
	Status    struct {
		Type        string
		ActiveFlags []string
	}
}

func (t daemonThread) state() string {
	switch t.Status.Type {
	case "active":
		if slices.Contains(t.Status.ActiveFlags, "waitingOnApproval") {
			return "approval"
		}
		if slices.Contains(t.Status.ActiveFlags, "waitingOnUserInput") {
			return "input"
		}
		return "active"
	case "idle", "systemError":
		return t.Status.Type
	}
	return "loaded"
}

func readCodex(ctx context.Context, path, profile string, limit int) ([]codexThread, bool) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return nil, true
	}
	dial := websocket.Dialer{NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	c, _, err := dial.DialContext(ctx, "ws://localhost/", nil)
	if err != nil {
		return nil, true
	}
	defer c.Close()
	c.SetReadLimit(4 << 20)
	c.SetReadDeadline(deadline)
	c.SetWriteDeadline(deadline)
	d := daemonClient{conn: c}
	init := map[string]any{"clientInfo": map[string]string{"name": "synaxis_inventory", "version": "1.0.0"}}
	if d.call("initialize", init, nil) != nil || c.WriteJSON(map[string]any{"method": "initialized", "params": struct{}{}}) != nil {
		return nil, true
	}
	var rows []codexThread
	index := map[string]int{}
	cursor := ""
	partial := false
	for page := 0; page < 8; page++ {
		var list struct {
			Data       []string
			NextCursor string
		}
		params := map[string]any{"limit": limit - len(rows)}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if d.call("thread/loaded/list", params, &list) != nil || list.Data == nil {
			return nil, true
		}
		for _, id := range list.Data {
			if !threadID.MatchString(id) {
				partial = true
				continue
			}
			if _, ok := index[id]; ok {
				continue
			}
			if len(rows) >= limit {
				partial = true
				break
			}
			index[id] = len(rows)
			rows = append(rows, codexThread{ID: id, Profile: profile, State: "loaded"})
		}
		cursor = list.NextCursor
		if cursor == "" || len(rows) >= limit {
			break
		}
	}
	partial = partial || cursor != ""
	if len(rows) == 0 {
		return nil, partial
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	// Only loaded threads can supply labels. Never request turns or retain previews.
	var meta struct {
		Data       []daemonThread
		NextCursor string
	}
	if d.call("thread/list", map[string]any{"includedThreadIds": ids, "limit": len(ids)}, &meta) != nil {
		return rows, true
	}
	for _, t := range meta.Data {
		if i, ok := index[t.ID]; ok {
			rows[i].State = t.state()
			if validWorkspace(t.Cwd) {
				rows[i].dir = t.Cwd
			}
			title := strings.Join(strings.Fields(t.Name), " ")
			if len([]rune(title)) > 96 {
				title = string([]rune(title)[:96]) + "…"
			}
			rows[i].title = title
			rows[i].Updated = t.UpdatedAt
		}
	}
	return rows, partial || meta.NextCursor != ""
}

func (a *agent) codexInventory(ctx context.Context) *codexInventory {
	var out codexInventory
	seen := map[string]bool{}
	for _, profile := range a.machineInfo().Profiles["Codex"] {
		if len(out.Threads) >= 100 || ctx.Err() != nil {
			out.Partial = true
			break
		}
		dir := filepath.Join(a.root, "Codex", profile)
		if linkName(a.root, "Codex", profile) {
			l, err := a.link("Codex", profile)
			if err != nil {
				continue
			}
			dir = l.Path
		}
		socket := filepath.Join(dir, "app-server-control", "app-server-control.sock")
		// Resolve Codex's short socket symlink before dialing. The original
		// path can exceed the Unix domain socket address limit on macOS.
		resolved, err := filepath.EvalSymlinks(socket)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			out.Partial = true
			continue
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		info, err := os.Lstat(resolved)
		control, e := os.Lstat(filepath.Dir(socket))
		if err != nil || e != nil || !control.IsDir() || info.Mode()&os.ModeSocket == 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
			out.Partial = true
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		rows, partial := readCodex(probe, resolved, profile, 100-len(out.Threads))
		cancel()
		out.Partial = out.Partial || partial
		out.Threads = append(out.Threads, rows...)
	}
	if len(out.Threads) == 0 && !out.Partial {
		return nil
	}
	slices.SortFunc(out.Threads, func(a, b codexThread) int {
		if a.Updated > b.Updated {
			return -1
		}
		if a.Updated < b.Updated {
			return 1
		}
		return strings.Compare(a.Profile+a.ID, b.Profile+b.ID)
	})
	return &out
}
func (a *agent) monitorCodex(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		inventory := a.codexInventory(probe)
		cancel()
		a.Lock()
		if !reflect.DeepEqual(inventory, a.loadedCodex) {
			a.loadedCodex = inventory
			a.notify()
		}
		a.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// The worker keeps absolute paths local. Only the owner can fetch captions.
func (i *codexInventory) captions() map[string]codexCaption {
	if i == nil {
		return nil
	}
	labels := make(map[string]codexCaption)
	for _, r := range i.Threads {
		folder := ""
		if r.dir != "" {
			folder = filepath.Base(r.dir)
		}
		labels[r.Profile+"/"+r.ID] = codexCaption{Title: r.title, Folder: folder}
	}
	return labels
}
