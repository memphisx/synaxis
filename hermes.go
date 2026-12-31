//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type hermesFeatures struct{ stream, resume, cost, usage bool }

func probeHermes() hermesFeatures {
	root, err := os.MkdirTemp("", "synaxis-hermes-")
	if err != nil {
		return hermesFeatures{}
	}
	defer os.RemoveAll(root)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaries["Hermes"], "chat", "--help")
	cmd.Dir, cmd.Env = root, profileEnv(root)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return hermesFeatures{}
	}
	help := string(out)
	stream := strings.Contains(help, "--format") && strings.Contains(help, "stream-json")
	usage := exec.CommandContext(ctx, binaries["Hermes"], "usage", "--help")
	usage.Dir, usage.Env, usage.WaitDelay = root, cmd.Env, time.Second
	advertised, err := usage.Output()
	return hermesFeatures{stream: stream, resume: stream && strings.Contains(help, "--resume"), cost: stream && strings.Contains(help, "--usage-file"), usage: err == nil && strings.Contains(string(advertised), "--json")}
}

// Never allow a positional selector such as "latest" in place of a session ID.
var hermesID = regexp.MustCompile(`^(?:[0-9]{8}_[0-9]{6}_[a-zA-Z0-9_-]{4,64}|local-[0-9a-f]{64})$`)

func validThread(tool, id string) bool {
	return threadID.MatchString(id) || tool == "Hermes" && hermesID.MatchString(id)
}

func hermesCost(dir string) *float64 {
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, "usage.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var report struct {
		Cost *float64 `json:"estimated_cost_usd"`
	}
	if json.NewDecoder(io.LimitReader(f, 65536)).Decode(&report) != nil || report.Cost == nil || *report.Cost < 0 {
		return nil
	}
	return report.Cost
}

// Usage is not proof of sign-in. Do not forward provider names, plan details,
// account identifiers, diagnostic messages or arbitrary CLI output.
func hermesQuotas(ctx context.Context, env []string) []quotaWindow {
	cmd := exec.CommandContext(ctx, binaries["Hermes"], "usage", "--json")
	cmd.Dir, cmd.Env, cmd.WaitDelay = os.TempDir(), env, time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(out, 65537))
	out.Close()
	if cmd.Wait() != nil || err != nil || len(data) > 65536 {
		return nil
	}
	return parseHermesQuotas(data)
}
func parseHermesQuotas(data []byte) []quotaWindow {
	var doc struct {
		Windows []struct {
			Label string
			Used  *float64 `json:"used_percent"`
			Reset string   `json:"resets_at"`
		}
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	var rows []quotaWindow
	for _, w := range doc.Windows {
		if w.Used == nil || *w.Used < 0 || *w.Used > 100 {
			continue
		}
		label := map[string]string{"session": "Session", "weekly": "Weekly", "daily": "Daily", "monthly": "Monthly", "5h": "5h", "7d": "7d"}[strings.ToLower(w.Label)]
		if label == "" {
			label = "Provider limit"
		}
		q := quotaWindow{Label: label, Used: int(math.Round(*w.Used))}
		if reset, err := time.Parse(time.RFC3339, w.Reset); err == nil && reset.Year() > 1970 && reset.Year() < 9999 {
			q.Reset = reset.UTC()
		}
		rows = append(rows, q)
		if len(rows) >= 8 {
			break
		}
	}
	return rows
}

// Hermes returns exit code zero for logged-out providers too. Never forward
// free-form diagnostic lines, account details or provider URLs.
func hermesSignIn(ctx context.Context, dir, provider string) (string, time.Time) {
	if !providerID.MatchString(provider) {
		return "unavailable", time.Time{}
	}
	cmd := exec.CommandContext(ctx, binaries["Hermes"], "auth", "status", provider)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, profileEnv(dir), time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "unavailable", time.Time{}
	}
	raw, err := io.ReadAll(io.LimitReader(out, 16385))
	out.Close()
	if cmd.Wait() != nil || err != nil || len(raw) > 16384 {
		return "unavailable", time.Time{}
	}
	return parseHermesSignIn(provider, string(raw), time.Now())
}
func parseHermesSignIn(provider, raw string, now time.Time) (string, time.Time) {
	confirmed := false
	var expiry time.Time
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == provider+": logged out" || strings.HasPrefix(line, provider+": logged out (") {
			return "unconfirmed", time.Time{}
		}
		if line == provider+": logged in" {
			confirmed = true
			continue
		}
		if value, ok := strings.CutPrefix(line, "expires_at: "); ok && confirmed {
			if t, err := time.Parse(time.RFC3339, value); err == nil && t.Year() > 2000 && t.Year() < 2100 {
				expiry = t.UTC()
			}
		}
	}
	if !confirmed {
		return "unavailable", time.Time{}
	}
	if !expiry.IsZero() && expiry.Before(now.Add(time.Hour)) {
		return "expiring", expiry
	}
	return "confirmed", expiry
}
