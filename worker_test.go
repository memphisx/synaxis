//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTerminal(t *testing.T) {
	a := agent{root: t.TempDir()}
	project := filepath.Join(t.TempDir(), "my project")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "marker"), []byte("workspace-selected"), 0600); err != nil {
		t.Fatal(err)
	}
	c := Command{Action: "start", Tool: "Shell", Profile: "work", ID: "demo", WorkDir: project}
	a.apply(c)
	if len(a.jobs) != 0 {
		t.Fatal("shell enabled")
	}
	a.tools = []string{"Shell"}
	a.apply(c)
	a.apply(Command{ID: c.ID, Action: "adjust", Adjustment: adjustment{Field: "columns", Value: 72}})
	a.apply(Command{ID: c.ID, Action: "input", Input: "echo $HOME; cat marker; stty size; exit\r"})
	for i := 0; i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		a.Lock()
		p := a.jobs[0]
		if p.Status != "running" {
			defer a.Unlock()
			if p.Columns != 72 || !bytes.Contains(p.Output, []byte("30 72")) || p.WorkDir != project || !bytes.Contains(p.Output, []byte("workspace-selected")) || p.Status != "exited" || !bytes.Contains(p.Output, []byte(a.root+"/Shell/work")) {
				t.Fatalf("%s %q", p.Status, p.Output)
			}
			return
		}
		a.Unlock()
	}
	a.apply(Command{ID: c.ID, Action: "stop"})
	t.Fatal("terminal timeout")
}

func TestClientResendsWindowAfterReconnect(t *testing.T) {
	key := strings.Repeat("k", 24)
	a := agent{dirty: make(chan struct{}, 1), jobs: []*proc{{Session: &Session{ID: "one", Output: []byte("old")}}}}
	rep := Report{Instance: "worker", Node: Node{Name: "lab"}}
	for i := 0; i < 2; i++ {
		server := httptest.NewServer(hub(strings.Repeat("a", 24), map[string]string{"lab": key}))
		base := "ws" + strings.TrimPrefix(server.URL, "http")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stopped := make(chan error, 1)
		go func() { stopped <- a.stream(ctx, base+"/stream/lab", key, &rep) }()
		view, _, err := websocket.DefaultDialer.Dial(base+"/events", http.Header{})
		if err != nil {
			t.Fatal(err)
		}
		view.SetReadDeadline(time.Now().Add(4 * time.Second))
		if err := view.WriteJSON(strings.Repeat("a", 24)); err != nil {
			t.Fatal(err)
		}
		read := func(want string) {
			t.Helper()
			for {
				var nodes map[string]Node
				if err := view.ReadJSON(&nodes); err != nil {
					t.Fatal(err)
				}
				if sessions := nodes["lab"].Sessions; len(sessions) > 0 && len(sessions[0].Output) > 0 {
					if got := string(sessions[0].Output); got != want {
						t.Fatalf("want %q, got %q", want, got)
					}
					return
				}
			}
		}
		if i == 0 {
			read("old")
			a.Lock()
			a.jobs[0].Output = append(a.jobs[0].Output, []byte("new")...)
			a.notify()
			a.Unlock()
			read("new")
		} else {
			read("oldnew")
		}
		cancel()
		if err := <-stopped; err != context.Canceled {
			t.Fatal(err)
		}
		view.Close()
		server.Close()
	}
}

func TestWatchdogThresholds(t *testing.T) {
	p := proc{Session: &Session{Limits: Limits{Mode: "watchdog", CPUPercent: 50, MemoryMiB: 64}}}
	p.CPU = 51
	if p.violation() != "" || p.violation() != "" {
		t.Fatal("early cutoff")
	}
	p.CPU = 50
	p.violation()
	p.CPU = 100
	if p.violation() != "" || p.violation() != "" || p.violation() != "CPU threshold exceeded" {
		t.Fatal("CPU sample count")
	}
	p.CPU = 0
	p.RSS = 65537
	if p.violation() != "" || p.violation() != "memory threshold exceeded" {
		t.Fatal("memory sample count")
	}
	p.Limits.Mode = "cgroup"
	if p.violation() != "" {
		t.Fatal("watchdog applied to kernel mode")
	}
}

func TestLimitsNeverDowngraded(t *testing.T) {
	for _, mode := range []string{"", "watchdog", "cgroup"} {
		a := agent{mode: mode, groupRoot: t.TempDir(), root: t.TempDir(), tools: []string{"Shell"}}
		a.apply(Command{Action: "start", Tool: "Shell", ID: "session", Profile: "test", Limits: Limits{Mode: "cgroup", CPUPercent: 100}})
		if len(a.jobs) != 1 || a.jobs[0].Status != "failed" || a.jobs[0].pid != 0 {
			t.Fatal("unrestricted fallback")
		}
	}
}

func TestTaskPromptIsOneArgument(t *testing.T) {
	prompt := "--flag\nreview 'quoted' $HOME; $(ignored)"
	for _, tool := range []string{"Codex", "Claude Code", "Hermes"} {
		args, err := taskArgs(Command{Tool: tool, TaskID: "task", Input: prompt})
		if err != nil || args[len(args)-1] != "Delegated task:\n"+prompt {
			t.Fatal(tool, args, err)
		}
	}
	if _, err := taskArgs(Command{Tool: "Shell", TaskID: "task", Input: prompt}); err == nil {
		t.Fatal("shell allowed")
	}
}

func TestMissingWorkingDirectory(t *testing.T) {
	a := agent{root: t.TempDir(), tools: []string{"Shell"}}
	a.apply(Command{ID: "missing", Action: "start", Tool: "Shell", Profile: "work", WorkDir: filepath.Join(t.TempDir(), "missing")})
	if len(a.jobs) != 1 || a.jobs[0].Status != "failed" || !bytes.Contains(a.jobs[0].Output, []byte("Working directory")) {
		t.Fatal("expected a failed launch with a working directory error")
	}
}

func TestOneShotOptions(t *testing.T) {
	for _, tc := range []struct{ tool, effort, want string }{
		{"Codex", "medium", "exec --json --model example/model --effort medium --"},
		{"Claude Code", "high", "--print --verbose --output-format stream-json --model example/model --effort high --"},
		{"Hermes", "", "chat --oneshot --model example/model --query"},
	} {
		c := Command{Tool: tc.tool, OneShot: &runOptions{Model: "example/model", Effort: tc.effort}, Input: "text with spaces"}
		args, err := taskArgs(c)
		if err != nil || strings.Join(args[:len(args)-1], " ") != tc.want || args[len(args)-1] != "Task:\n"+c.Input {
			t.Fatal(args, err)
		}
	}
	for _, bad := range []Command{{Tool: "Shell", OneShot: &runOptions{}, Input: "test"}, {Tool: "Hermes", OneShot: &runOptions{Effort: "high"}, Input: "test"}, {Tool: "Codex", OneShot: &runOptions{Model: "--help"}, Input: "test"}, {Tool: "Claude Code", OneShot: &runOptions{}}} {
		if _, err := taskArgs(bad); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
}

func TestLiveLimits(t *testing.T) {
	p := proc{Session: &Session{Status: "running"}, cpuOver: 2, memOver: 1}
	p.adjust(adjustment{"cpu", 125}, "watchdog")
	p.adjust(adjustment{"memory", 512}, "watchdog")
	if p.Limits != (Limits{"watchdog", 125, 512}) || p.cpuOver+p.memOver != 0 {
		t.Fatal(p.Limits)
	}
	p.adjust(adjustment{"cpu", -1}, "watchdog")
	if p.ControlError == "" || p.Limits.CPUPercent != 125 {
		t.Fatal("invalid adjustment")
	}
	p.adjust(adjustment{"cpu", 0}, "watchdog")
	p.adjust(adjustment{"memory", 0}, "watchdog")
	if p.Limits != (Limits{}) || p.ControlError != "" {
		t.Fatal("limits not removed")
	}
	p.adjust(adjustment{"cpu", 80}, "cgroup")
	if p.ControlError == "" {
		t.Fatal("ungrouped adjustment accepted")
	}
}

func TestRuntimeStops(t *testing.T) {
	for _, reason := range []string{"timed out", "stopped"} {
		t.Run(reason, func(t *testing.T) {
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\ntrap 'echo cleaned; exit 0' TERM\necho ready\nwhile :;do read -r line;done\n"), 0700); err != nil {
				t.Fatal(err)
			}
			a := agent{root: t.TempDir(), tools: []string{"Codex"}, dirty: make(chan struct{}, 1)}
			c := Command{Action: "start", Profile: "work", ID: "limited", Tool: "Codex", TimeoutMinutes: 1}
			a.apply(c)
			defer func() { a.apply(Command{ID: c.ID, Action: "stop"}); a.cleanup.Wait() }()
			deadline := time.After(5 * time.Second)
			triggered := false
			for {
				select {
				case <-deadline:
					t.Fatal("stop did not finish")
				case <-a.dirty:
				}
				a.Lock()
				p := a.jobs[0]
				if p.Status != "running" {
					a.Unlock()
					if p.Status != reason || !bytes.Contains(p.Output, []byte("cleaned")) || p.Deadline != nil || p.Stopping || p.timer != nil {
						t.Fatalf("unexpected stop %s %q", p.Status, p.Output)
					}
					return
				}
				if !triggered && bytes.Contains(p.Output, []byte("ready")) {
					triggered = true
					if p.Deadline == nil || p.timer == nil || p.TimeoutMinutes != 1 {
						a.Unlock()
						t.Fatal("missing deadline")
					}
					if reason == "timed out" {
						a.stopAfter(p, time.Millisecond, false)
						a.Unlock()
					} else {
						a.Unlock()
						a.apply(Command{ID: c.ID, Action: "graceful-stop"})
					}
					continue
				}
				a.Unlock()
			}
		})
	}
}

func TestClientCapacity(t *testing.T) {
	a := agent{capacityPath: filepath.Join(t.TempDir(), "capacity.json"), tools: []string{"Shell"}}
	if err := a.loadCapacity(); err != nil || a.capacity.Limit != 12 {
		t.Fatal(err)
	}
	a.apply(Command{Action: "capacity", Capacity: &launchPolicy{Limit: 2, Drain: true}})
	if a.capacityError {
		t.Fatal("capacity change failed")
	}
	a.apply(Command{Action: "capacity", Capacity: &launchPolicy{Limit: 13}})
	if !a.capacityError || !a.capacity.Drain {
		t.Fatal("invalid capacity accepted")
	}
	if err := a.loadCapacity(); err != nil || !a.capacity.Drain || a.capacity.Limit != 2 {
		t.Fatal(err)
	}
	a.apply(Command{Action: "start", Tool: "Shell", Profile: "work", ID: "new"})
	if len(a.jobs) != 0 {
		t.Fatal("launch while drained")
	}
	p := peer{Node: Node{Capacity: a.capacity}}
	if p.slots() != 0 {
		t.Fatal("drained slots")
	}
	p.Capacity = &launchPolicy{Limit: 3}
	p.Sessions = []*Session{{Status: "running"}, {Status: "exited"}}
	p.queue = []Command{{Action: "start"}}
	if p.slots() != 1 {
		t.Fatal("running and queued jobs must consume slots")
	}
	p.queue = append(p.queue, Command{Action: "capacity"})
	if p.slots() != 0 {
		t.Fatal("launch during pending policy change")
	}
}

func TestPerProfileAdmission(t *testing.T) {
	policy := &launchPolicy{Limit: 6, PerProfile: 2}
	p := peer{Node: Node{Capacity: policy, Sessions: []*Session{{Status: "running", Tool: "Codex", Profile: "Work"}, {Status: "exited", Tool: "Codex", Profile: "work"}}}}
	c := Command{Action: "start", Tool: "Codex", Profile: "work"}
	if !p.canLaunch("Codex", "work", nil) || p.canLaunch("Codex", "work", []Command{c}) {
		t.Fatal("staged admission")
	}
	p.queue = []Command{c}
	if p.canLaunch("Codex", "work", nil) || !p.canLaunch("Codex", "other", nil) || !p.canLaunch("Hermes", "work", nil) {
		t.Fatal("queued admission")
	}
	policy.PerProfile = 1
	a := agent{capacity: policy, tools: []string{"Codex"}, jobs: []*proc{{Session: p.Sessions[0]}}}
	a.apply(c)
	if len(a.jobs) != 1 {
		t.Fatal("worker bypassed profile cap")
	}
	policy.PerProfile = -1
	if policy.valid() {
		t.Fatal("negative cap accepted")
	}
}

func TestClientMaintenance(t *testing.T) {
	start := time.Now().UTC().Add(-time.Hour)
	end := start.Add(2 * time.Hour)
	policy := launchPolicy{Group: "builders", Limit: 6, Maintenance: &maintenanceWindow{Start: start, End: end}}
	if !policy.blockedAt(start) || policy.blockedAt(start.Add(-1)) || policy.blockedAt(end) {
		t.Fatal("window boundaries")
	}
	p := peer{Node: Node{Capacity: &policy}}
	if p.slots() != 0 {
		t.Fatal("scheduler bypassed maintenance")
	}
	a := agent{capacityPath: filepath.Join(t.TempDir(), "policy"), tools: []string{"Shell"}}
	a.apply(Command{Action: "capacity", Capacity: &policy})
	if err := a.loadCapacity(); err != nil || a.capacity.Group != "builders" || !a.capacity.blockedAt(start) {
		t.Fatal(err)
	}
	a.apply(Command{Action: "start", Tool: "Shell", Profile: "work", ID: "new"})
	if len(a.jobs) != 0 {
		t.Fatal("worker bypassed maintenance")
	}
	policy.Drain = true
	if !policy.blockedAt(end) {
		t.Fatal("manual drain ignored")
	}
	policy.Maintenance.End = start
	if policy.valid() {
		t.Fatal("zero duration")
	}
	policy.Maintenance = nil
	policy.Group = "invalid group"
	if policy.valid() {
		t.Fatal("invalid group")
	}
}
