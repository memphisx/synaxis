//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
