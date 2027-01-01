//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Read only the documented agent list. Never inspect the provider's private
// state files or forward arbitrary fields, logs or command output.
type claudeEntry struct {
	Kind, ID, Name, State, Cwd, SessionID string
}

func (a *agent) claudeList(c Command) {
	if !valid.MatchString(c.Profile) || !valid.MatchString(c.RequestID) || a.upgradingHarness() || a.updateDrain {
		return
	}
	env, err := a.launchEnv("Claude Code", c.Profile)
	if err != nil {
		return
	}
	go func() {
		page := &chatPage{ID: c.Profile, Request: c.RequestID, Missing: true}
		defer func() { a.Lock(); a.chatResponse = appendPage(a.chatResponse, page); a.Unlock(); a.notify() }()
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binaries["Claude Code"], "agents", "--json", "--all")
		cmd.Dir = os.TempDir()
		cmd.Env = env
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return
		}
		raw, err := io.ReadAll(io.LimitReader(out, 2<<20))
		out.Close()
		if cmd.Wait() != nil || err != nil {
			return
		}
		var rows []claudeEntry
		if json.Unmarshal(raw, &rows) != nil {
			return
		}
		result := []claudeEntry{}
		for _, r := range rows {
			if r.Kind != "background" && r.Kind != "interactive" {
				continue
			}
			if r.Kind != "background" || !valid.MatchString(r.ID) || strings.HasPrefix(r.ID, "-") {
				r.ID = ""
			}
			if !threadID.MatchString(r.SessionID) {
				r.SessionID = ""
			}
			if len(r.Name) > 180 {
				r.Name = ""
			}
			if len(r.State) > 32 {
				r.State = ""
			}
			r.Cwd = filepath.Base(r.Cwd)
			if len(r.Cwd) > 180 || r.Cwd == "." {
				r.Cwd = ""
			}
			result = append(result, r)
			if len(result) >= 60 {
				break
			}
		}
		page.Data, err = json.Marshal(result)
		page.Missing = err != nil
	}()
}
