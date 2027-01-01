//go:build !controlplane

package main

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"
)

// A login has a separate PTY, never a Session, recovery file or activity log.
// All state except PTY I/O is protected by the agent mutex.
type profileLogin struct {
	frame loginFrame
	cmd   *exec.Cmd
	tty   *os.File
	input chan string
	done  chan struct{}
}

func (a *agent) loggingIn() bool { return a.login != nil && a.login.frame.State == "running" }

func (a *agent) disconnectLogin() {
	a.Lock()
	defer a.Unlock()
	if a.loggingIn() {
		a.stopLogin()
	}
}

func (a *agent) stopLogin() {
	l := a.login
	l.frame.State = "cancelled"
	l.frame.Output = nil
	_ = syscall.Kill(-l.cmd.Process.Pid, syscall.SIGKILL)
	a.notify()
}

func (a *agent) handleLogin(c Command) {
	if !valid.MatchString(c.ID) {
		return
	}
	if c.Operation != "begin" {
		if !a.loggingIn() || c.ID != a.login.frame.ID {
			return
		}
		switch c.Operation {
		case "cancel":
			a.stopLogin()
		case "input":
			if len(c.Input) <= 4096 {
				select {
				case a.login.input <- c.Input:
				default:
					a.stopLogin()
				}
			}
		}
		return
	}
	if a.loggingIn() {
		return
	}
	l := &profileLogin{frame: loginFrame{ID: c.ID, State: "failed"}}
	a.login = l
	if !valid.MatchString(c.Profile) || !slices.Contains(a.tools, c.Tool) || a.check != nil && a.check.State == "checking" {
		return
	}
	var args []string
	switch c.Tool {
	case "Claude Code":
		args = []string{"auth", "login"}
	case "Codex":
		args = []string{"login", "--device-auth"}
	case "Hermes":
		args = []string{"model"}
	default:
		return
	}
	env, err := a.launchEnv(c.Tool, c.Profile)
	if err != nil {
		return
	}
	cmd := exec.Command(binaries[c.Tool], args...)
	cmd.Env = append(env, "BROWSER=false", "NO_COLOR=1")
	cmd.Dir = os.TempDir()
	tty, err := terminal(cmd)
	if err != nil {
		return
	}
	a.check = nil
	l.cmd, l.tty, l.input, l.done = cmd, tty, make(chan string, 16), make(chan struct{})
	l.frame.State = "running"
	a.cleanup.Add(1)
	go a.runLogin(l, c)
}

func (a *agent) runLogin(l *profileLogin, c Command) {
	defer a.cleanup.Done()
	defer close(l.done)
	defer l.tty.Close()
	timer := time.AfterFunc(10*time.Minute, func() {
		a.Lock()
		defer a.Unlock()
		if a.login == l && a.loggingIn() {
			a.stopLogin()
		}
	})
	defer timer.Stop()
	go func() {
		for {
			select {
			case <-l.done:
				return
			case input := <-l.input:
				if _, err := l.tty.WriteString(input); err != nil {
					return
				}
			}
		}
	}()
	buf := make([]byte, 4096)
	for {
		n, err := l.tty.Read(buf)
		if n > 0 {
			a.Lock()
			if a.login == l && a.loggingIn() {
				if len(l.frame.Output)+n > 65536 {
					a.stopLogin()
				} else {
					// Published prefixes stay immutable while the stream serializes them.
					l.frame.Output = append(l.frame.Output, buf[:n]...)
					a.notify()
				}
			}
			a.Unlock()
		}
		if err != nil {
			break
		}
	}
	err := l.cmd.Wait()
	a.Lock()
	defer a.Unlock()
	if a.login != l {
		return
	}
	state := l.frame.State
	if state == "running" {
		state = "failed"
		text := bytes.ToLower(l.frame.Output)
		switch {
		case c.Tool == "Claude Code" && (bytes.Contains(text, []byte("keychain")) || bytes.Contains(text, []byte("couldn't save your login"))):
			state = "keychain"
		case bytes.Contains(text, []byte("expired")):
			state = "expired"
		case bytes.Contains(text, []byte("permission denied")):
			state = "permissions"
		case bytes.Contains(text, []byte("timed out")) || bytes.Contains(text, []byte("network error")):
			state = "network"
		}
		if err == nil {
			state = "complete"
		}
	}
	log.Printf("Profile sign-in tool=%q profile=%q state=%s", c.Tool, c.Profile, state)
	a.login = &profileLogin{frame: loginFrame{ID: c.ID, State: state}}
	if state == "complete" {
		a.checkProfile(c)
		if a.check != nil && a.check.State == "checking" {
			a.login.frame.Verification = "checking"
		}
	}
	a.notify()
}
