//go:build !controlplane

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	}
	ok := available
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
