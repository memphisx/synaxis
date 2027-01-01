//go:build !controlplane

package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const agentLabel = "org.synaxis.client"
const serviceMarker = "Managed by Synaxis client"

type clientService struct {
	local                                              bool
	platform, home, exe, name, server, workspace, path string
	shell                                              bool
}

func (s clientService) keyFile() string {
	path := pairedFile(s.home, s.name, s.server)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return path
	}
	return filepath.Join(s.home, ".synaxis", "client.key")
}
func (s clientService) file() string {
	if s.platform == "darwin" {
		return filepath.Join(s.home, "Library", "LaunchAgents", agentLabel+".plist")
	}
	return filepath.Join(s.home, ".config", "systemd", "user", "synaxis-client.service")
}

func unitQuote(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(text) + `"`
}
func plistText(text string) string {
	var out strings.Builder
	xml.EscapeText(&out, []byte(text))
	return out.String()
}

func (s clientService) render() (string, error) {
	u, err := url.Parse(s.server)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !valid.MatchString(s.name) {
		return "", fmt.Errorf("provide -client NAME and a control plane HTTP(S) URL without credentials or query parameters")
	}
	if !filepath.IsAbs(s.exe) || !filepath.IsAbs(s.home) || (s.workspace != "" && !filepath.IsAbs(s.workspace)) {
		return "", fmt.Errorf("service paths must be absolute")
	}
	for _, v := range []string{s.exe, s.home, s.workspace, s.path, s.server} {
		if strings.ContainsAny(v, "\x00\r\n") {
			return "", fmt.Errorf("invalid service path or URL")
		}
	}
	args := []string{s.exe, "-client", s.name, "-server", s.server}
	if s.local {
		args = append(args, "-local")
	} else {
		args = append(args, "-local=false")
	}
	if s.shell {
		args = append(args, "-shell")
	}
	env := [][2]string{{"SYNAXIS_KEY_FILE", s.keyFile()}, {"PATH", s.path}}
	if os.Getenv("SYNAXIS_HERMES_ACP") == "1" {
		env = append(env, [2]string{"SYNAXIS_HERMES_ACP", "1"})
	}
	if os.Getenv("SYNAXIS_HOST_HISTORY") == "1" {
		env = append(env, [2]string{"SYNAXIS_HOST_HISTORY", "1"})
	}
	if err := validateTranscript(os.Getenv("SYNAXIS_RESUME_KEY_FILE")); err != nil {
		return "", err
	}
	if key := os.Getenv("SYNAXIS_RESUME_KEY_FILE"); key != "" {
		if !filepath.IsAbs(key) || strings.ContainsAny(key, "\r\n") {
			return "", fmt.Errorf("invalid recovery key path")
		}
		if _, err := readRecoveryPolicy(); err != nil {
			return "", err
		}
		env = append(env, [2]string{"SYNAXIS_RESUME_KEY_FILE", key})
		for _, name := range []string{"SYNAXIS_RESUME_LIMIT", "SYNAXIS_RESUME_MAX_AGE", "SYNAXIS_RESUME_RECORDING", "SYNAXIS_RESUME_TRANSCRIPT", "SYNAXIS_CHAT_HISTORY"} {
			if value := os.Getenv(name); value != "" {
				env = append(env, [2]string{name, value})
			}
		}
	}
	if err := checkWorkspaceMode(s.workspace); err != nil {
		return "", err
	}
	if os.Getenv("SYNAXIS_WORKSPACE_STRICT") == "1" {
		env = append(env, [2]string{"SYNAXIS_WORKSPACE_STRICT", "1"})
		if os.Getenv("SYNAXIS_CHAT_FILES") == "1" {
			env = append(env, [2]string{"SYNAXIS_CHAT_FILES", "1"})
			if os.Getenv("SYNAXIS_CHAT_AUTOSAVE") == "1" {
				env = append(env, [2]string{"SYNAXIS_CHAT_AUTOSAVE", "1"})
			}
			if os.Getenv("SYNAXIS_CHAT_RESTORE") == "1" {
				env = append(env, [2]string{"SYNAXIS_CHAT_RESTORE", "1"})
			}
			if port := previewPort(); port != "" {
				env = append(env, [2]string{"SYNAXIS_CHAT_PREVIEW_PORT", port})
			}
		}
	}
	if mode, err := workspaceGitMode(); err != nil {
		return "", err
	} else if raw := os.Getenv("SYNAXIS_GIT_SOURCES"); raw != "" {
		if _, err := stageSources(raw, mode); err != nil {
			return "", err
		}
		env = append(env, [2]string{"SYNAXIS_GIT_SOURCES", raw}, [2]string{"SYNAXIS_WORKSPACE_GIT", mode})
	} else if mode != "" {
		env = append(env, [2]string{"SYNAXIS_WORKSPACE_GIT", mode})
	}
	if raw := os.Getenv("SYNAXIS_API_PROFILES"); raw != "" {
		if _, err := loadAPIProfiles(raw); err != nil {
			return "", err
		}
		env = append(env, [2]string{"SYNAXIS_API_PROFILES", raw})
	}
	if raw := os.Getenv("SYNAXIS_PROFILE_PRESETS_FILE"); raw != "" {
		if _, err := readPresets(raw); err != nil {
			return "", err
		}
		env = append(env, [2]string{"SYNAXIS_PROFILE_PRESETS_FILE", raw})
	}
	if raw := os.Getenv("SYNAXIS_GIT_REMOTES"); raw != "" {
		if _, err := trustedRemotes(raw, os.Getenv("SYNAXIS_WORKSPACE_GIT")); err != nil {
			return "", err
		}
		env = append(env, [2]string{"SYNAXIS_GIT_REMOTES", raw})
	}
	if s.workspace != "" {
		env = append(env, [2]string{"SYNAXIS_WORKSPACE_ROOT", s.workspace})
	}
	var b strings.Builder
	if s.platform == "darwin" {
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<!-- %s -->
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array>
`, serviceMarker, agentLabel)
		for _, v := range args {
			fmt.Fprintf(&b, "<string>%s</string>\n", plistText(v))
		}
		b.WriteString("</array>\n<key>EnvironmentVariables</key><dict>\n")
		for _, pair := range env {
			fmt.Fprintf(&b, "<key>%s</key><string>%s</string>\n", pair[0], plistText(pair[1]))
		}
		fmt.Fprintf(&b, `</dict>
<key>WorkingDirectory</key><string>%s</string>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><true/>
<key>ThrottleInterval</key><integer>10</integer>
</dict></plist>
`, plistText(s.home))
	} else if s.platform == "linux" {
		fmt.Fprintf(&b, "# %s\n[Unit]\nDescription=Synaxis client\n\n[Service]\nWorkingDirectory=%%h\n", serviceMarker)
		for _, pair := range env {
			fmt.Fprintf(&b, "Environment=%s\n", unitQuote(pair[0]+"="+pair[1]))
		}
		b.WriteString("ExecStart=")
		args[0] = ":" + args[0]
		for i, v := range args {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(unitQuote(v))
		}
		b.WriteString("\nRestart=always\nRestartSec=10\n\n[Install]\nWantedBy=default.target\n")
	} else {
		return "", fmt.Errorf("unsupported platform")
	}
	return b.String(), nil
}

func (s clientService) manage(action string) error {
	file := s.file()
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	run := func(bin string, args ...string) error {
		cmd := exec.Command(bin, args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	if action == "status" {
		if s.platform == "darwin" {
			return run("launchctl", "print", domain+"/"+agentLabel)
		}
		return run("systemctl", "--user", "status", "synaxis-client.service")
	}
	if action == "uninstall" {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), serviceMarker) {
			return fmt.Errorf("unmanaged service file")
		}
		if s.platform == "darwin" {
			if exec.Command("launchctl", "print", domain+"/"+agentLabel).Run() == nil {
				if err := run("launchctl", "bootout", domain+"/"+agentLabel); err != nil {
					return err
				}
			}
		} else if err := run("systemctl", "--user", "disable", "--now", "synaxis-client.service"); err != nil {
			return err
		}
		if err := os.Remove(file); err != nil {
			return err
		}
		if s.platform == "linux" {
			return run("systemctl", "--user", "daemon-reload")
		}
		return nil
	}
	if action != "install" && action != "print" {
		return fmt.Errorf("use -service install, print, status or uninstall")
	}
	data, err := s.render()
	if err != nil {
		return err
	}
	if action == "print" {
		fmt.Print(data)
		return nil
	}
	info, err := os.Lstat(s.keyFile())
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("pair in the foreground first or create a private key file at %s with mode 0600", s.keyFile())
	}
	key, err := os.ReadFile(s.keyFile())
	if err != nil || len(strings.TrimSpace(string(key))) < 24 {
		return fmt.Errorf("invalid client key file")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(file)
		return fmt.Errorf("could not write service file")
	}
	if s.platform == "darwin" {
		return run("launchctl", "bootstrap", domain, file)
	}
	if err := run("systemctl", "--user", "daemon-reload"); err != nil {
		return err
	}
	return run("systemctl", "--user", "enable", "--now", "synaxis-client.service")
}

func manageClient(action, name, server string, shell bool) error {
	return manageLocalClient(action, name, server, shell, false)
}
func manageLocalClient(action, name, server string, shell, local bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var dirs []string
	for _, path := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(path) {
			dirs = append(dirs, path)
		}
	}
	s := clientService{local: local, platform: runtime.GOOS, home: home, exe: exe, name: name, server: server, shell: shell, workspace: os.Getenv("SYNAXIS_WORKSPACE_ROOT"), path: strings.Join(dirs, ":")}
	if action == "install" {
		if _, err := s.render(); err != nil {
			return err
		}
		if _, err := os.Lstat(s.file()); os.IsNotExist(err) {
			if _, err := os.Lstat(s.keyFile()); os.IsNotExist(err) {
				if _, err := clientPair(context.Background(), s.home, s.name, s.server, os.Stderr, 2*time.Second); err != nil {
					return err
				}
			}
		}
	}
	return s.manage(action)
}
