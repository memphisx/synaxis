//go:build !controlplane

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Inspect the invoking shell. A login service can have a different PATH.
// Never include raw provider output, environment values or server URLs.
func clientDoctor(w io.Writer) bool {
	tools := []string{"Codex", "Claude Code", "Hermes"}
	versions := toolVersions(context.Background(), tools)
	available := false
	for _, tool := range tools {
		status := "missing from PATH"
		if _, err := exec.LookPath(binaries[tool]); err == nil {
			available = true
			status = versions[tool]
			if status == "" {
				status = "found, version unavailable"
			}
		}
		fmt.Fprintf(w, "%s  %s\n", tool, status)
		if versions[tool] != "" {
			doctorChat(w, tool)
		}
	}
	profiles, profileErr := loadAPIProfiles(os.Getenv("SYNAXIS_API_PROFILES"))
	if profileErr != nil {
		fmt.Fprintln(w, profileErr)
	}
	if len(profiles) > 0 {
		available = true
		fmt.Fprintf(w, "Synaxis API  %d configured profiles (offline check)\n", len(profiles))
	}
	ok := available && profileErr == nil
	if !available {
		fmt.Fprintln(w, "Install a harness or add its directory to PATH before starting a harness client.")
	}
	presets, err := readPresets(os.Getenv("SYNAXIS_PROFILE_PRESETS_FILE"))
	if err != nil {
		fmt.Fprintln(w, "Check SYNAXIS_PROFILE_PRESETS_FILE, file permissions and MCP executables.")
		ok = false
	} else {
		fmt.Fprintf(w, "Launch presets  %d configured\n", len(presets))
	}
	root := os.Getenv("SYNAXIS_WORKSPACE_ROOT")
	if checkWorkspaceMode(root) != nil || root != "" && !doctorWorkspace(root) {
		fmt.Fprintln(w, "Check SYNAXIS_WORKSPACE_ROOT and SYNAXIS_WORKSPACE_STRICT.")
		ok = false
	} else if root != "" {
		fmt.Fprintln(w, "Workspace  directory available")
	}
	mode, modeErr := workspaceGitMode()
	_, sourceErr := stageSources(os.Getenv("SYNAXIS_GIT_SOURCES"), mode)
	_, remoteErr := trustedRemotes(os.Getenv("SYNAXIS_GIT_REMOTES"), mode)
	_, gitErr := exec.LookPath("git")
	if modeErr != nil || sourceErr != nil || remoteErr != nil || mode != "" && gitErr != nil {
		fmt.Fprintln(w, "Check Git installation, workspace mode, sources and trusted remotes.")
		ok = false
	} else if mode != "" {
		fmt.Fprintf(w, "Workspace Git  %s\n", mode)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(w, "Home directory unavailable.")
		return false
	}
	if _, err := os.Stat(filepath.Dir(socketPath(home, "", ""))); err == nil {
		clients, _ := localClients(home, "", "")
		if len(clients) > 0 {
			for _, c := range clients {
				if !c.Connected {
					fmt.Fprintf(w, "%s  disconnected, check the server and pairing\n", c.Name)
					ok = false
				} else {
					fmt.Fprintf(w, "%s  connected\n", c.Name)
				}
				for _, tool := range tools {
					if c.Defaults[tool] == "(unavailable)" {
						fmt.Fprintf(w, "%s  choose a new %s CLI default in Profiles\n", c.Name, tool)
						ok = false
					}
				}
			}
			return ok
		}
	}
	fmt.Fprintln(w, "No local broker detected. Start a client with local terminals enabled to check its connection.")
	return ok
}
func doctorWorkspace(root string) bool {
	if !filepath.IsAbs(root) || !validWorkspace(root) {
		return false
	}
	info, err := os.Stat(root)
	return err == nil && info.IsDir()
}

// Report advertised CLI support without creating a conversation or using
// credentials. A terminal-only installation remains usable.
func doctorChat(w io.Writer, tool string) {
	dir, err := os.MkdirTemp("", "synaxis-doctor-")
	if err != nil {
		fmt.Fprintln(w, "  Could not create a temporary profile")
		return
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	help := func(args ...string) string {
		cmd := exec.CommandContext(ctx, binaries[tool], append(args, "--help")...)
		cmd.Dir, cmd.Env, cmd.WaitDelay = dir, profileEnv(dir), time.Second
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
	var chat, resume bool
	switch tool {
	case "Codex":
		chat = strings.Contains(help("exec"), "--json")
		resume = strings.Contains(help("exec", "resume"), "--json")
	case "Claude Code":
		h := help()
		chat = strings.Contains(h, "--print") && strings.Contains(h, "--output-format") && strings.Contains(h, "stream-json")
		resume = strings.Contains(h, "--resume")
	case "Hermes":
		h := help("chat")
		chat = strings.Contains(h, "--oneshot") && strings.Contains(h, "--format") && strings.Contains(h, "stream-json")
		resume = strings.Contains(h, "--resume")
	}
	switch {
	case !chat:
		fmt.Fprintln(w, "  Structured chat unconfirmed. Check the CLI version or use Terminal.")
	case !resume:
		fmt.Fprintln(w, "  Structured chat advertised. Resume support unconfirmed.")
	default:
		fmt.Fprintln(w, "  Structured chat and resume advertised.")
	}
}
