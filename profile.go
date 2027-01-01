//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

func profileEnv(dir string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8", "TERM=xterm-256color", "HOME=" + dir, "CODEX_HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "HERMES_HOME=" + dir, "XDG_CONFIG_HOME=" + dir + "/config", "XDG_DATA_HOME=" + dir + "/data"}
}

// Run directly on the client so login prompts and status output never enter
// the session stream, history or task pipeline.
func profileCommand(root, action, tool, profile string) (*exec.Cmd, error) {
	if !valid.MatchString(profile) || linkName(root, tool, profile) {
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
	dir := filepath.Join(root, tool, profile)
	if action == "setup" {
		if _, err := ensureProfile(root, tool, profile); err != nil {
			return nil, err
		}
	} else {
		for _, part := range []string{root, filepath.Join(root, tool), dir} {
			if info, err := os.Lstat(part); err != nil || !info.IsDir() {
				return nil, fmt.Errorf("profile directory unavailable")
			}
		}
	}
	cmd.Dir = dir
	cmd.Env = providerEnv(tool, profileEnv(dir))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd, nil
}

// Status probes are separate from interactive sign-in.
// No pipes are attached. stdout/stderr (which may contain account data)
// go to the null device and only a coarse result is reported.
func probeProfile(ctx context.Context, root, tool, profile string) string {
	cmd, err := profileCommand(root, "status", tool, profile)
	if err != nil {
		return "unavailable"
	}
	return probeCommand(ctx, cmd)
}
func probeCommand(ctx context.Context, cmd *exec.Cmd) string {
	probe := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	probe.Dir, probe.Env = cmd.Dir, cmd.Env
	err := probe.Run()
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
	if a.loggingIn() {
		return
	}
	if (c.Tool != "Codex" && c.Tool != "Claude Code" && c.Tool != "Hermes") || !valid.MatchString(c.Profile) || !slices.Contains(a.tools, c.Tool) || a.check != nil && a.check.State == "checking" {
		return
	}
	a.check = &profileCheck{Tool: c.Tool, Profile: c.Profile, State: "checking", At: time.Now().UTC()}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		state := "unavailable"
		var windows []quotaWindow
		var expires time.Time
		if c.Tool == "Hermes" {
			if env, err := a.launchEnv(c.Tool, c.Profile); err == nil {
				dir := filepath.Join(a.root, c.Tool, c.Profile)
				provider := ""
				if !linkName(a.root, c.Tool, c.Profile) {
					provider = loadProfileDefaults(dir, c.Tool).StatusProvider
				}
				if provider != "" {
					state, expires = hermesSignIn(ctx, dir, provider)
				}
				if a.hermes.usage {
					windows = hermesQuotas(ctx, env)
				}
				if provider == "" && len(windows) > 0 {
					state = "usage"
				}
			}
		} else if linkName(a.root, c.Tool, c.Profile) {
			if env, err := a.launchEnv(c.Tool, c.Profile); err == nil {
				args := []string{"login", "status"}
				if c.Tool == "Claude Code" {
					args = []string{"auth", "status"}
				}
				cmd := exec.Command(binaries[c.Tool], args...)
				cmd.Env = env
				cmd.Dir = os.TempDir()
				state = probeCommand(ctx, cmd)
			}
		} else {
			state = probeProfile(ctx, a.root, c.Tool, c.Profile)
		}
		log.Printf("Profile check tool=%q profile=%q state=%s", c.Tool, c.Profile, state)
		result := &profileCheck{Expires: expires, Quotas: windows, Tool: c.Tool, Profile: c.Profile, State: state, At: time.Now().UTC()}
		if state == "confirmed" && c.Tool == "Codex" {
			if env, err := a.launchEnv(c.Tool, c.Profile); err == nil {
				codexAccount(ctx, env, result)
			}
		}
		a.Lock()
		if state == "confirmed" && c.Tool == "Claude Code" {
			result.Quotas = a.claudeWindows(c.Profile, result.At)
		}
		// Retain the original failure for history and supervision. A fresh
		// confirmation retires only the prompt in the live inbox.
		if state == "confirmed" {
			for _, job := range a.jobs {
				if job.Tool == c.Tool && job.Profile == c.Profile && job.ProviderIssue == "auth" && job.ProviderIssueAt != nil && job.ProviderIssueAt.Before(result.At) {
					job.ProviderIssueAt = nil
				}
			}
		}
		k := watchedProfile{c.Tool, c.Profile}
		if _, ok := a.watched[k]; ok {
			a.setWatched(k, state, result.At, expires)
		}
		if c.Action == "profile-login" && a.login != nil && a.login.frame.ID == c.ID {
			a.login.frame.Verification = state
		}
		a.check = result
		a.Unlock()
		a.notify()
	}()
}

const archivedPrefix = ".archived-"

func toolHome(root, tool string) (string, error) {
	if binaries[tool] == "" {
		return "", fmt.Errorf("unknown tool")
	}
	dir := filepath.Join(root, tool)
	for _, part := range []string{root, dir} {
		if err := os.MkdirAll(part, 0700); err != nil {
			return "", err
		}
		if info, err := os.Lstat(part); err != nil || !info.IsDir() {
			return "", fmt.Errorf("invalid profile root")
		}
	}
	return dir, nil
}

func ensureProfile(root, tool, name string) (string, error) {
	if !valid.MatchString(name) || linkName(root, tool, name) {
		return "", fmt.Errorf("invalid profile name")
	}
	dir, err := toolHome(root, tool)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(filepath.Join(dir, archivedPrefix+name)); !os.IsNotExist(err) {
		return "", fmt.Errorf("profile archived or inaccessible")
	}
	path := filepath.Join(dir, name)
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		return "", fmt.Errorf("invalid profile directory")
	}
	return path, nil
}

// Called with the agent lock held. Destructive operations are restricted to archived profiles.
func (a *agent) editProfile(c Command) string {
	if c.Operation == "local-default" || c.Operation == "local-reset" {
		if !c.validProfileEdit() || !slices.Contains(a.tools, c.Tool) || a.localName == "" {
			return "Local sessions unavailable"
		}
		return a.setLocalDefault(c)
	}
	if a.loggingIn() {
		return "Finish sign-in first"
	}
	if linkName(a.root, c.Tool, c.Profile) || external(c.NewName) {
		return "Manage linked profiles locally with -link or -unlink"
	}
	if !c.validProfileEdit() || !slices.Contains(a.tools, c.Tool) {
		return "Invalid profile request"
	}
	if a.check != nil && a.check.State == "checking" {
		return "Wait for sign-in checks to finish"
	}
	if c.Operation == "archive" || c.Operation == "rename" || c.Operation == "purge" {
		if name, _ := a.localDefault(c.Tool); strings.EqualFold(name, c.Profile) {
			return "Change or clear the local default before moving this profile"
		}
	}
	affected := func(p *proc) bool {
		return p.Tool == c.Tool && (strings.EqualFold(p.Profile, c.Profile) || strings.EqualFold(p.Profile, c.NewName))
	}
	for _, p := range a.jobs {
		if affected(p) && p.Status == "running" {
			return "Stop active sessions first"
		}
	}
	dir, err := toolHome(a.root, c.Tool)
	if err != nil {
		return "Profile storage unavailable"
	}
	if c.Operation == "defaults" {
		if c.Defaults == nil || c.Defaults.Preset != "" && a.presets[c.Defaults.Preset].Tool != c.Tool {
			return "Launch preset unavailable"
		}
		if !c.Defaults.valid(c.Tool) || !c.Defaults.available(&machineInfo{Presets: a.presets.names(), MCPServers: a.presets.servers()}, c.Tool) {
			return "MCP selection unavailable"
		}
		path := filepath.Join(dir, c.Profile)
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return "Source profile unavailable"
		}
		if err := saveJSON(filepath.Join(path, profileSettings), c.Defaults); err != nil {
			return "Unable to save profile defaults"
		}
		return ""
	}
	from, to := c.Profile, c.NewName
	switch c.Operation {
	case "archive":
		to = archivedPrefix + from
	case "restore":
		to = from
		from = archivedPrefix + from
	case "create":
		to = from
	}
	if c.Operation == "create" || c.Operation == "rename" {
		if _, err := os.Lstat(filepath.Join(dir, archivedPrefix+to)); !os.IsNotExist(err) {
			return "Destination name is archived or unavailable"
		}
	}
	if c.Operation == "purge" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return "Profile storage unavailable"
		}
		defer root.Close()
		name := archivedPrefix + c.Profile
		if info, err := root.Lstat(name); err != nil || !info.IsDir() {
			return "Archived profile unavailable"
		}
		if err := root.RemoveAll(name); err != nil {
			return "Removal incomplete. Check profile storage."
		}
	} else if c.Operation == "create" {
		if err := os.Mkdir(filepath.Join(dir, to), 0700); err != nil {
			return "Cannot create profile. Check the name and permissions."
		}
	} else {
		if info, err := os.Lstat(filepath.Join(dir, from)); err != nil || !info.IsDir() {
			return "Source profile unavailable"
		}
		d, err := os.Open(dir)
		if err != nil {
			return "Profile storage unavailable"
		}
		defer d.Close()
		if moveProfile(int(d.Fd()), from, to) != nil {
			return "Cannot move profile. Check destination name and permissions."
		}
	}
	for _, p := range a.jobs {
		if affected(p) {
			p.CanContinue = false
			p.CanResumeTerminal = false
			p.saved = time.Time{}
		}
	}
	a.check = nil
	a.checkpoint()
	return ""
}

const profileSettings = ".synaxis-profile.json"

func loadProfileDefaults(dir, tool string) profileDefaults {
	path := filepath.Join(dir, profileSettings)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return profileDefaults{}
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return profileDefaults{}
	}
	defer f.Close()
	var d profileDefaults
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &d) != nil || !d.valid(tool) {
		return profileDefaults{}
	}
	return d
}

// Claude scopes its macOS credentials with CLAUDE_CONFIG_DIR. Keep the OS
// account's home and login name available to the native credential service.
// Never copy the parent environment (it may contain unrelated provider keys).
func providerEnv(tool string, env []string) []string {
	if runtime.GOOS != "darwin" || tool != "Claude Code" {
		return env
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		for i, v := range env {
			if strings.HasPrefix(v, "HOME=") {
				env[i] = "HOME=" + home
			}
		}
	}
	if u, err := user.Current(); err == nil && u.Username != "" {
		env = append(env, "USER="+u.Username, "LOGNAME="+u.Username)
	}
	return env
}
