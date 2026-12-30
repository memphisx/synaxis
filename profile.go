//go:build !controlplane

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

func profileEnv(dir string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8", "TERM=xterm-256color", "HOME=" + dir, "CODEX_HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "HERMES_HOME=" + dir, "XDG_CONFIG_HOME=" + dir + "/config", "XDG_DATA_HOME=" + dir + "/data"}
}

// Run directly on the client so login prompts and status output never enter
// the session stream, history or task pipeline.
func profileCommand(root, action, tool, profile string) (*exec.Cmd, error) {
	if !valid.MatchString(profile) {
		return nil, fmt.Errorf("invalid profile name")
	}
	var args []string
	switch tool {
	case "Codex":
		args = []string{"login"}
	case "Claude Code":
		args = []string{"auth", "login"}
	case "Hermes":
		args = []string{"model"}
	default:
		return nil, fmt.Errorf("unsupported profile tool")
	}
	switch action {
	case "setup":
	case "status":
		switch tool {
		case "Codex":
			args = []string{"login", "status"}
		case "Claude Code":
			args = []string{"auth", "status"}
		default:
			return nil, fmt.Errorf("local status is available for Codex and Claude Code")
		}
	default:
		return nil, fmt.Errorf("use setup or status")
	}
	cmd := exec.Command(binaries[tool], args...)
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	dir := root
	for _, part := range []string{tool, profile} {
		dir = filepath.Join(dir, part)
		if action == "setup" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				return nil, err
			}
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("expected a profile directory at %s", dir)
		}
	}
	cmd.Dir = dir
	cmd.Env = profileEnv(dir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd, nil
}

// The operator can request a provider status probe, never a login command.
// No pipes are attached. stdout/stderr (which may contain account data)
// go to the null device and only a coarse result is reported.
func probeProfile(ctx context.Context, root, tool, profile string) string {
	cmd, err := profileCommand(root, "status", tool, profile)
	if err != nil {
		return "unavailable"
	}
	probe := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	probe.Dir, probe.Env = cmd.Dir, cmd.Env
	err = probe.Run()
	if err == nil {
		return "confirmed"
	}
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && ctx.Err() == nil {
		return "unconfirmed"
	}
	return "unavailable"
}

// Caller owns the agent lock. Only one probe runs at a time per machine.
func (a *agent) checkProfile(c Command) {
	if (c.Tool != "Codex" && c.Tool != "Claude Code") || !valid.MatchString(c.Profile) || !slices.Contains(a.tools, c.Tool) || a.check != nil && a.check.State == "checking" {
		return
	}
	a.check = &profileCheck{Tool: c.Tool, Profile: c.Profile, State: "checking", At: time.Now().UTC()}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		state := probeProfile(ctx, a.root, c.Tool, c.Profile)
		a.Lock()
		a.check = &profileCheck{Tool: c.Tool, Profile: c.Profile, State: state, At: time.Now().UTC()}
		a.Unlock()
		a.notify()
	}()
}
