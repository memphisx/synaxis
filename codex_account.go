//go:build !controlplane

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"slices"
	"time"
)

// A short-lived, profile-scoped app server. Never forward its output, account
// metadata or token balances. Older versions can omit either RPC.
func codexAccount(ctx context.Context, env []string, check *profileCheck) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaries["Codex"], "app-server", "--listen", "stdio://")
	cmd.Env, cmd.Dir = env, os.TempDir()
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if cmd.Start() != nil {
		return
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	readCatalogue(in, out, check)
}

func readCatalogue(in io.Writer, out io.Reader, check *profileCheck) {
	enc := json.NewEncoder(in)
	scanner := bufio.NewScanner(io.LimitReader(out, 4<<20))
	scanner.Buffer(nil, 1<<20)
	seq := 0
	call := func(method string, params any, target any) bool {
		seq++
		if enc.Encode(map[string]any{"method": method, "id": seq, "params": params}) != nil {
			return false
		}
		for scanner.Scan() {
			var res struct {
				ID     int
				Method string
				Result json.RawMessage
			}
			if json.Unmarshal(scanner.Bytes(), &res) != nil || res.ID != seq || res.Method != "" {
				continue
			}
			return len(res.Result) > 0 && (target == nil || json.Unmarshal(res.Result, target) == nil)
		}
		return false
	}
	if !call("initialize", map[string]any{"clientInfo": map[string]string{"name": "synaxis", "version": "1.0.0"}}, nil) {
		return
	}
	if enc.Encode(map[string]string{"method": "initialized"}) != nil {
		return
	}
	params := map[string]any{"limit": 50, "includeHidden": false}
	for range 4 {
		var page struct {
			Data []struct {
				Model  string
				Hidden bool
			}
			NextCursor string
		}
		if !call("model/list", params, &page) {
			break
		}
		for _, m := range page.Data {
			if !m.Hidden && modelID.MatchString(m.Model) && !slices.Contains(check.Models, m.Model) && len(check.Models) < 64 {
				check.Models = append(check.Models, m.Model)
			}
		}
		if page.NextCursor == "" || len(check.Models) >= 64 {
			break
		}
		params["cursor"] = page.NextCursor
	}
	type window struct {
		UsedPercent        *int
		WindowDurationMins int
		ResetsAt           int64
	}
	var limits struct {
		RateLimits struct{ Primary, Secondary *window }
	}
	if !call("account/rateLimits/read", struct{}{}, &limits) {
		return
	}
	for _, w := range []*window{limits.RateLimits.Primary, limits.RateLimits.Secondary} {
		if w == nil || w.UsedPercent == nil || *w.UsedPercent < 0 || *w.UsedPercent > 100 || w.WindowDurationMins < 1 || w.WindowDurationMins > 525600 {
			continue
		}
		q := quotaWindow{Minutes: w.WindowDurationMins, Used: *w.UsedPercent}
		if w.ResetsAt > 0 && w.ResetsAt < 253402300800 {
			q.Reset = time.Unix(w.ResetsAt, 0).UTC()
		}
		check.Quotas = append(check.Quotas, q)
	}
}
