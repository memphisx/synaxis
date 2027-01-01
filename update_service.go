//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var unitArg = regexp.MustCompile(`^("(?:[^"\\]|\\.)*")`)

func serviceArgs(platform string, data []byte) ([]string, error) {
	fail := errors.New("service is not managed by Synaxis")
	if !strings.Contains(string(data), serviceMarker) {
		return nil, fail
	}
	var args []string
	if platform == "darwin" {
		var p struct {
			Args []string `xml:"dict>array>string"`
		}
		if xml.Unmarshal(data, &p) != nil {
			return nil, fail
		}
		args = p.Args
	} else {
		for _, line := range strings.Split(string(data), "\n") {
			text, ok := strings.CutPrefix(line, "ExecStart=")
			if !ok {
				continue
			}
			if args != nil {
				return nil, fail
			}
			for text != "" {
				raw := unitArg.FindString(text)
				value, err := strconv.Unquote(raw)
				if err != nil {
					return nil, fail
				}
				args = append(args, strings.ReplaceAll(value, "%%", "%"))
				text = strings.TrimSpace(text[len(raw):])
			}
		}
		if len(args) > 0 {
			args[0] = strings.TrimPrefix(args[0], ":")
		}
	}
	if len(args) < 5 || !filepath.IsAbs(args[0]) || args[1] != "-client" || !valid.MatchString(args[2]) || args[3] != "-server" {
		return nil, fail
	}
	return args, nil
}
func installedService() (clientService, error) {
	home, err := os.UserHomeDir()
	s := clientService{home: home, platform: runtime.GOOS}
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(s.file())
	if err != nil {
		return s, err
	}
	args, err := serviceArgs(s.platform, data)
	if err != nil {
		return s, err
	}
	s.exe, s.name, s.server = args[0], args[2], args[4]
	fi, err := os.Lstat(s.exe)
	if err != nil || !fi.Mode().IsRegular() {
		return s, errors.New("service binary must be a regular file")
	}
	return s, nil
}
func (s clientService) restart() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if s.platform == "darwin" {
		return exec.CommandContext(ctx, "launchctl", "kickstart", "-k", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentLabel)).Run()
	}
	return exec.CommandContext(ctx, "systemctl", "--user", "restart", "synaxis-client.service").Run()
}
func (s clientService) pid() int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var data []byte
	var err error
	if s.platform == "darwin" {
		data, err = exec.CommandContext(ctx, "launchctl", "print", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentLabel)).Output()
		if err != nil {
			return 0
		}
		data = regexp.MustCompile(`(?m)^\tpid = [0-9]+`).Find(data)
		data = []byte(strings.TrimPrefix(string(data), "\tpid = "))
	} else {
		data, err = exec.CommandContext(ctx, "systemctl", "--user", "show", "--property=MainPID", "--value", "synaxis-client.service").Output()
		if err != nil {
			return 0
		}
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}
func (s clientService) updateDir() string {
	return filepath.Join(s.home, ".synaxis", "updates", s.name)
}

type updateReply struct {
	PID             int
	Revision, Nonce string
	Busy, Connected bool
	Heartbeat       int64
}

func updateLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func (a *agent) serviceMonitor(ctx context.Context, s clientService) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		a.pollService(s)
	}
}
func (a *agent) pollService(s clientService) {
	dir := s.updateDir()
	lock := filepath.Join(dir, "lock")
	raw, err := os.ReadFile(filepath.Join(dir, "request"))
	held := false
	if err == nil && len(raw) == 32 {
		f, e := updateLock(lock)
		held = errors.Is(e, syscall.EWOULDBLOCK)
		if f != nil {
			f.Close()
		}
	}
	a.Lock()
	a.updateDrain = held
	if a.updates == nil || a.updates.Draining != held {
		state := updateStatus{Policy: "manual"}
		if a.updates != nil {
			state = *a.updates
		}
		state.Draining = held
		a.updates = &state
		a.notify()
	}
	busy := a.upgradingHarness() || a.loggingIn() || a.check != nil && a.check.State == "checking"
	for _, p := range a.jobs {
		if p.Status == "running" {
			busy = true
		}
	}
	reply := updateReply{os.Getpid(), buildRevision, string(raw), busy, a.connected, time.Now().UnixNano()}
	a.Unlock()
	if held {
		_ = saveJSON(filepath.Join(dir, "reply"), reply)
	}
}
func (s clientService) await(ctx context.Context, nonce string, pid int, rev string, idle, wait bool) error {
	var heartbeat int64
	deadline := time.Now().Add(40 * time.Second)
	if idle {
		deadline = time.Now().Add(6 * time.Second)
	}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		var r updateReply
		data, _ := os.ReadFile(filepath.Join(s.updateDir(), "reply"))
		if json.Unmarshal(data, &r) == nil && r.Nonce == nonce {
			if idle && r.PID == pid {
				if !r.Busy {
					return nil
				}
				if !wait {
					return errors.New("client busy; retry with --when-idle")
				}
				if heartbeat != r.Heartbeat {
					heartbeat = r.Heartbeat
					deadline = time.Now().Add(6 * time.Second)
				}
			} else if !idle && r.PID != pid && r.Revision == rev && r.Connected && s.pid() == r.PID {
				return nil
			}
		}
		if time.Now().After(deadline) {
			if idle {
				return errNoDrain
			}
			return errors.New("updated service did not reconnect")
		}
	}
}
