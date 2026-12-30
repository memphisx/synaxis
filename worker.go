//go:build !controlplane

package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type proc struct {
	*Session
	tty   *os.File
	pid   int
	input chan string
}
type agent struct {
	sync.Mutex
	root  string
	tools []string
	jobs  []*proc
	dirty chan struct{}
}

func (a *agent) notify() {
	select {
	case a.dirty <- struct{}{}:
	default:
	}
}

func (a *agent) apply(c Command) {
	a.Lock()
	defer a.Unlock()
	for _, p := range a.jobs {
		if p.ID != c.ID {
			continue
		}
		if p.Status == "running" {
			switch c.Action {
			case "input":
				select {
				case p.input <- c.Input:
				default:
					log.Print("terminal input queue full")
				}
			case "stop":
				syscall.Kill(-p.pid, syscall.SIGKILL)
			}
		}
		return
	}
	if c.Action != "start" || !valid.MatchString(c.ID) || !valid.MatchString(c.Profile) {
		return
	}
	allowed := false
	for _, t := range a.tools {
		if c.Tool == t {
			allowed = true
		}
	}
	if !allowed {
		return
	}
	if len(a.jobs) >= 12 {
		for i, p := range a.jobs {
			if p.Status != "running" {
				a.jobs = append(a.jobs[:i], a.jobs[i+1:]...)
				break
			}
		}
	}
	if len(a.jobs) >= 12 {
		return
	}
	p := &proc{Session: &Session{ID: c.ID, Profile: c.Profile, Tool: c.Tool, Status: "failed"}, input: make(chan string, 128)}
	a.jobs = append(a.jobs, p)
	dir := filepath.Join(a.root, c.Tool, c.Profile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		p.Output = []byte(err.Error())
		return
	}
	cmd := exec.Command(binaries[c.Tool])
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8", "TERM=xterm-256color", "HOME=" + dir, "CODEX_HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "HERMES_HOME=" + dir, "XDG_CONFIG_HOME=" + dir + "/config", "XDG_DATA_HOME=" + dir + "/data"}
	tty, err := terminal(cmd)
	if err != nil {
		p.Output = []byte(err.Error())
		return
	}
	p.tty = tty
	p.pid = cmd.Process.Pid
	p.Status = "running"
	go func() {
		for s := range p.input {
			if _, err := tty.WriteString(s); err != nil {
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 8192)
		for {
			n, err := tty.Read(buf)
			a.Lock()
			p.Output = append(p.Output, buf[:n]...)
			a.notify()
			if extra := len(p.Output) - 32768; extra > 0 {
				p.Output = p.Output[extra:]
				p.Offset += int64(extra)
			}
			a.Unlock()
			if err != nil {
				break
			}
		}
		tty.Close()
		err := cmd.Wait()
		a.Lock()
		defer a.Unlock()
		close(p.input)
		p.Status = "exited"
		if err != nil {
			p.Status = err.Error()
		}
		p.CPU = 0
		p.RSS = 0
		a.notify()
	}()
}
func (a *agent) sample() {
	out, err := exec.Command("ps", "-axo", "pgid=,pcpu=,rss=").Output()
	if err != nil {
		return
	}
	type usage struct {
		cpu float64
		rss int
	}
	groups := map[int]usage{}
	for _, line := range strings.Split(string(out), "\n") {
		var id, kb int
		var cpu float64
		if n, _ := fmt.Sscan(line, &id, &cpu, &kb); n == 3 {
			g := groups[id]
			groups[id] = usage{g.cpu + cpu, g.rss + kb}
		}
	}
	a.Lock()
	defer a.Unlock()
	for _, p := range a.jobs {
		if p.Status == "running" {
			g := groups[p.pid]
			p.CPU = g.cpu
			p.RSS = g.rss
		}
	}
}
func worker(name, server, key string, shell bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	a := agent{dirty: make(chan struct{}, 1), root: filepath.Join(home, ".synaxis", "profiles")}
	for _, tool := range []string{"Codex", "Claude Code", "Hermes", "Shell"} {
		if tool == "Shell" && !shell {
			continue
		}
		if _, err := exec.LookPath(binaries[tool]); err == nil {
			a.tools = append(a.tools, tool)
		}
	}
	log.Printf("%s offers %v", name, a.tools)
	rep := Report{Node: Node{Name: name, Tools: a.tools}, Instance: rand.Text()}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	url := strings.Replace(strings.TrimRight(server, "/"), "http", "ws", 1) + "/stream/" + name
	for ctx.Err() == nil {
		err := a.stream(ctx, url, key, &rep)
		if ctx.Err() != nil {
			break
		}
		log.Printf("Disconnected (%v), retrying", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	a.Lock()
	defer a.Unlock()
	for _, p := range a.jobs {
		if p.Status == "running" {
			syscall.Kill(-p.pid, syscall.SIGKILL)
		}
	}
}

func (a *agent) stream(ctx context.Context, url, key string, rep *Report) error {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	c, _, err := dialer.DialContext(ctx, url, http.Header{"Authorization": {"Bearer " + key}})
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetReadLimit(2 << 20)
	incoming := make(chan []Command)
	failed := make(chan error, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			var commands []Command
			c.SetReadDeadline(time.Now().Add(7 * time.Second))
			if err := c.ReadJSON(&commands); err != nil {
				failed <- err
				return
			}
			if len(commands) > 0 {
				select {
				case incoming <- commands:
				case <-done:
					return
				}
			}
		}
	}()
	seen := cursors{}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	send := func() error {
		a.Lock()
		n := rep.Node
		for _, p := range a.jobs {
			n.Sessions = append(n.Sessions, p.Session)
		}
		frame := *rep
		frame.Node = seen.delta(n)
		a.Unlock()
		return writeFrame(c, frame)
	}
	if err := send(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return err
		case commands := <-incoming:
			for _, cmd := range commands {
				if cmd.Seq > rep.Ack {
					a.apply(cmd)
					rep.Ack = cmd.Seq
				}
			}
		case <-ticker.C:
			a.sample()
		case <-a.dirty:
			// Coalesce terminal bursts into a single frame.
			time.Sleep(12 * time.Millisecond)
		}
		if err := send(); err != nil {
			return err
		}
	}
}
