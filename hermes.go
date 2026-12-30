//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type hermesFeatures struct{ stream, resume, cost bool }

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
	return hermesFeatures{stream, stream && strings.Contains(help, "--resume"), stream && strings.Contains(help, "--usage-file")}
}

// Never allow a positional selector such as "latest" in place of a session ID.
var hermesID = regexp.MustCompile(`^[0-9]{8}_[0-9]{6}_[a-zA-Z0-9_-]{4,64}$`)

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
