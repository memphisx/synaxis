//go:build !controlplane

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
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
	a := agent{root: filepath.Join(home, ".synaxis", "profiles")}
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
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)
	var next time.Time
	for {
		if time.Now().After(next) {
			a.sample()
			next = time.Now().Add(2 * time.Second)
		}
		a.Lock()
		rep.Sessions = nil
		for _, p := range a.jobs {
			rep.Sessions = append(rep.Sessions, p.Session)
		}
		data, _ := json.Marshal(rep)
		a.Unlock()
		req, err := http.NewRequest("POST", strings.TrimRight(server, "/")+"/sync/"+name, bytes.NewReader(data))
		if err != nil {
			log.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		res, err := client.Do(req)
		if err != nil {
			log.Print(err)
		} else {
			var cmds []Command
			if res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(&cmds) == nil {
				for _, c := range cmds {
					if c.Seq > rep.Ack {
						a.apply(c)
						rep.Ack = c.Seq
					}
				}
			} else {
				log.Println("sync failed", res.Status)
			}
			res.Body.Close()
		}
		select {
		case <-done:
			a.Lock()
			for _, p := range a.jobs {
				if p.Status == "running" {
					syscall.Kill(-p.pid, syscall.SIGKILL)
				}
			}
			a.Unlock()
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}
