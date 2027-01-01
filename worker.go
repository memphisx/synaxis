//go:build !controlplane

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type proc struct {
	messages                  []apiMessage
	limits                    map[string]claudeLimit
	archive                   *turnArchive
	timer                     *time.Timer
	permissionReply           chan string
	saved                     time.Time
	thread                    string
	cpuOver, memOver, missing int
	group                     *os.File
	stopped                   string
	*Session
	tty   *os.File
	pid   int
	input chan string
}
type agent struct {
	snapshotLock           sync.Mutex
	snapshots              [2]projectSnapshot
	versions               []fileVersion
	apiProfiles            map[string]apiProfile
	harnessPath            string
	harnessUpdaters        []string
	harnessResult          *harnessUpdate
	refreshTools           bool
	chatResponse           []*chatPage
	updates                *updateStatus
	updateActions          chan string
	updateDrain            bool
	localName, localServer string
	connected              bool
	login                  *profileLogin
	loadedCodex            *codexInventory
	links                  string
	capacity               *launchPolicy
	capacityPath           string
	capacityError          bool
	recovery               *recoveryStore
	recoveryError          bool
	profileResult          *profileResult
	workspaceRoot          string
	gitMode                string
	presets                launchPresets
	gitSources             map[string]string
	gitRemotes             map[string]string
	gitResult              *gitResult
	gitBusy                bool
	launchRoot             *os.File
	listing                bool
	workspace              *workspacePage
	hermes                 hermesFeatures
	watched                map[watchedProfile]profileCheck
	check                  *profileCheck
	host                   *hostUsage
	mode, groupRoot        string
	cleanup                sync.WaitGroup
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

func (p *proc) kill() {
	if p.group != nil {
		killGroup(p.group)
	}
	_ = syscall.Kill(-p.pid, syscall.SIGKILL)
}

// The agent lock serializes timer callbacks with stop requests and exit reports.
func (a *agent) stopAfter(p *proc, delay time.Duration, force bool) {
	if p.timer != nil {
		p.timer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		a.Lock()
		defer a.Unlock()
		if p.timer != timer || p.Status != "running" {
			return
		}
		if force {
			p.kill()
			return
		}
		a.gracefulStop(p, "timed out")
	})
	p.timer = timer
}
func (a *agent) gracefulStop(p *proc, reason string) {
	if p.Stopping || p.stopped != "" || p.pid <= 0 {
		return
	}
	p.Stopping = true
	p.stopped = reason
	_ = syscall.Kill(-p.pid, syscall.SIGTERM)
	a.stopAfter(p, 10*time.Second, true)
	a.notify()
}
func (a *agent) apply(c Command) {
	capture := a.beforeTurn(c)
	a.Lock()
	defer a.Unlock()
	a.applyLocked(c)
	if capture != nil {
		for _, p := range a.jobs {
			if p.ID == c.ID {
				p.Capture = capture
				break
			}
		}
	}
}
func (a *agent) applyLocked(c Command) {
	if c.Action == "session-files" {
		a.inspectSession(c)
		return
	}
	if c.Action == "claude-list" {
		a.claudeList(c)
		return
	}
	if c.Action == "chat-page" {
		a.chatRequest(c)
		return
	}
	if c.Action == "update-harness" {
		a.updateHarness(c)
		return
	}
	if c.Action == "update-client" {
		a.queueUpdate(c)
		return
	}
	if (a.updateDrain || a.upgradingHarness()) && c.needsIdleUpdater() {
		return
	}
	if c.Action == "profile-login" {
		a.handleLogin(c)
		return
	}

	if c.Action == "capacity" {
		a.capacityError = !c.Capacity.valid() || a.capacityPath == "" || saveJSON(a.capacityPath, c.Capacity) != nil
		if !a.capacityError {
			a.capacity = c.Capacity
		}
		a.notify()
		return
	}
	if c.Action == "edit-profile" {
		a.profileResult = &profileResult{Request: c.ID, Error: a.editProfile(c)}
		return
	}
	if c.Action == "git" {
		a.inspectGit(c)
		return
	}
	if c.Action == "browse" {
		a.browse(c)
		return
	}
	if c.Action == "check-profile" {
		a.checkProfile(c)
		return
	}
	for _, p := range a.jobs {
		if p.ID != c.ID {
			continue
		}
		if p.Status == "running" {
			switch c.Action {
			case "permission":
				p.decide(c)
			case "input":
				select {
				case p.input <- c.Input:
				default:
					log.Print("terminal input queue full")
				}
			case "adjust":
				p.adjust(c.Adjustment, a.mode)
				a.notify()
			case "graceful-stop":
				a.gracefulStop(p, "stopped")
			case "stop":
				p.kill()
			}
		}
		return
	}
	if !c.validOpen() || !c.validImage() {
		return
	}
	var parent *proc
	var thread string
	if c.Action == "start" && c.Parent != "" {
		for _, prev := range a.jobs {
			if prev.ID == c.Parent {
				next, ok := prev.followUp(c)
				if !ok || !validThread(prev.Tool, prev.thread) || prev.Tool == "Hermes" && !a.hermes.resume {
					return
				}
				parent, thread, c = prev, prev.thread, next
				break
			}
		}
		if parent == nil {
			return
		}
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
	if a.capacity != nil {
		if a.capacity.blockedAt(time.Now()) {
			return
		}
		running, matching := 0, 0
		for _, job := range a.jobs {
			if job.Status == "running" {
				running++
				if job.Tool == c.Tool && strings.EqualFold(job.Profile, c.Profile) {
					matching++
				}
			}
		}
		if running >= a.capacity.Limit || (a.capacity.PerProfile > 0 && matching >= a.capacity.PerProfile) {
			return
		}
	}
	name, _ := slash(c.Input)
	fork := c.ForkAt != "" || c.Tool == "Codex" && c.OneShot != nil && c.OneShot.Native && name == "fork" && parent != nil
	if len(a.jobs) >= 12 {
		for i, p := range a.jobs {
			if p.Status != "running" && !(fork && p == parent) {
				a.jobs = append(a.jobs[:i], a.jobs[i+1:]...)
				if p.CanContinue {
					a.checkpoint()
				}
				break
			}
		}
	}
	if len(a.jobs) >= 12 {
		return
	}
	p := &proc{Session: &Session{Parent: c.Parent, OneShot: c.OneShot, Limits: c.Limits, ID: c.ID, Profile: c.Profile, Tool: c.Tool, Status: "failed"}, input: make(chan string, 128)}
	if fork {
		p.BranchedFrom = c.Parent
		p.Parent = ""
	} else if parent != nil {
		p.BranchedFrom = parent.BranchedFrom
	}
	a.jobs = append(a.jobs, p)
	stage := "validation"
	defer func() {
		if p.Status == "failed" {
			p.Diagnostic = diagnose(stage, string(p.Output))
			log.Printf("Session %s tool=%q profile=%q failed before launch stage=%s reason=%q", p.ID, p.Tool, p.Profile, stage, p.Diagnostic.Reason)
		}
	}()
	stage = "limits"
	if c.TimeoutMinutes < 0 || c.TimeoutMinutes > maxRunMinutes {
		p.Output = []byte("Invalid runtime limit.")
		return
	}
	if !c.Limits.validFor(a.mode) {
		p.Output = []byte("Requested limits unavailable on this client.")
		return
	}
	stage = "workspace"
	if c.Open == "join" {
		r := a.loadedCodex.find(c.Profile, c.Conversation)
		if c.WorkDir != "" || r == nil || (a.launchRoot != nil && (r.dir == "" || !workspaceAllowed(a.workspaceRoot, r.dir))) {
			p.Output = []byte("This thread is no longer loaded or its folder is outside the allowed workspace.")
			return
		}
		if a.launchRoot != nil {
			c.WorkDir = r.dir
		}
		p.CodexThread = c.Conversation
	}
	if !validWorkspace(c.WorkDir) {
		p.Output = []byte("Expected an absolute working directory.")
		return
	}
	var pinned *os.File
	if a.launchRoot != nil {
		var err error
		pinned, err = openLaunchDir(a.launchRoot, a.workspaceRoot, c.WorkDir)
		if err != nil {
			p.Output = []byte("Working directory must be an available visible directory inside the configured workspace root. Symlinks are not allowed.")
			return
		}
		defer pinned.Close()
		if c.WorkDir == "" {
			c.WorkDir = a.workspaceRoot
		}
	} else if c.WorkDir != "" {
		info, err := os.Stat(c.WorkDir)
		if err != nil || !info.IsDir() {
			p.Output = []byte("Working directory missing or inaccessible on this client.")
			return
		}
	}
	p.WorkDir = c.WorkDir
	if c.BaseCommit != "" && (a.gitMode != "worktree" || pinned == nil || !matchesStageCommit(pinned, c.BaseCommit)) {
		p.Output = []byte("The selected checkout must be clean and at the published commit. Review its Git state before retrying.")
		return
	}
	if c.Tool == "Synaxis" && c.TaskID != "" && c.OneShot == nil {
		c.OneShot = &runOptions{}
		p.OneShot = c.OneShot
	}
	stage = "profile"
	env, err := a.launchEnv(c.Tool, c.Profile)
	if err != nil {
		p.Output = []byte(err.Error())
		return
	}
	if c.OneShot != nil && c.OneShot.ACP && (!a.hermes.resume || os.Getenv("SYNAXIS_HERMES_ACP") != "1") {
		p.Output = []byte("Hermes ACP is not enabled on this client.")
		return
	}
	p.HermesStream = c.OneShot != nil && c.Tool == "Hermes" && a.hermes.stream
	var costDir string
	if p.HermesStream && a.hermes.cost {
		costDir, _ = os.MkdirTemp("", "synaxis-cost-")
		if costDir != "" {
			defer func() {
				if p.tty == nil {
					os.RemoveAll(costDir)
				}
			}()
		}
	}
	if c.Conversation != "" {
		thread = c.Conversation
	}
	if thread != "" {
		for _, other := range a.jobs {
			if other.Status == "running" && other.Tool == c.Tool && strings.EqualFold(other.Profile, c.Profile) && strings.EqualFold(other.thread, thread) {
				p.Output = []byte("This conversation is already open on this client.")
				return
			}
		}
		p.thread = thread
	}
	stage = "options"
	if c.ForkAt != "" && (parent == nil || c.Tool == "Claude Code" && (a.host == nil || !a.host.Options[c.Tool].ForkSession)) {
		p.Output = []byte("Branching unavailable on this client.")
		return
	}
	args, err := clientArgs(c, thread, p.HermesStream, costDir)
	if err != nil {
		p.Output = []byte(err.Error())
		return
	}
	if c.Tool == "Claude Code" && c.OneShot != nil && a.host != nil && a.host.Options[c.Tool].PartialMessages {
		args = append([]string{"--include-partial-messages"}, args...)
	}
	args, env, err = a.applyPreset(c, args, env)
	if err != nil {
		p.Output = []byte(err.Error())
		return
	}
	var cmd *exec.Cmd
	if c.Tool == "Synaxis" {
		self, e := os.Executable()
		if e != nil {
			p.Output = []byte("API runner unavailable.")
			return
		}
		cmd = exec.Command(self, "-api-turn")
		cmd.Stdin, err = a.prepareAPI(c, p, parent, thread)
		if err != nil {
			p.Output = []byte(err.Error())
			return
		}
	} else {
		cmd = exec.Command(binaries[c.Tool], args...)
	}
	if c.Tool == "Codex" && c.hasMedia() && c.OneShot != nil && !c.OneShot.Native {
		cmd.Stdin = strings.NewReader("Task:\n" + c.textInput())
	}
	if c.Tool == "Claude Code" && c.hasMedia() {
		if a.host == nil || !a.host.Options[c.Tool].ImageStream || c.OneShot == nil {
			p.Output = []byte("Claude image input unavailable.")
			return
		}
		cmd.Stdin = strings.NewReader(claudeImageTurn(c))
	}
	cmd.Dir = c.WorkDir
	cmd.Env = env
	stage = "process"
	var group *os.File
	if c.Limits.Mode == "cgroup" {
		var err error
		group, err = attachGroup(a.groupRoot, cmd, c.Limits)
		if err != nil {
			p.Output = []byte(err.Error())
			return
		}
	}
	var closeHook func()
	if (c.OneShot != nil && c.OneShot.Review && !c.OneShot.Native) || (c.Tool == "Synaxis" && a.apiProfiles[c.Profile].hasTools()) {
		closeHook, err = a.attachPermissionHook(cmd, p)
		if err != nil {
			releaseGroup(group)
			p.Output = []byte("Permission bridge unavailable.")
			return
		}
	}
	if pinned != nil {
		err = pinLaunch(cmd, pinned)
	}
	var tty *os.File
	var rpc <-chan bool
	if err == nil && c.OneShot != nil && (c.OneShot.Native || c.OneShot.ACP) {
		tty, rpc, err = a.startCodexTurn(cmd, p, c, thread)
	} else if err == nil {
		tty, err = terminal(cmd)
	}
	if err != nil {
		if closeHook != nil {
			closeHook()
		}
		releaseGroup(group)
		p.Output = []byte(err.Error())
		return
	}
	if a.recovery != nil && a.recovery.extended && c.TaskID == "" && c.OneShot != nil {
		p.archive = &turnArchive{Prompt: c.Input, ImageAttached: c.hasMedia()}
	}
	record := c
	record.Parent = p.Parent
	chatLog := a.recovery.newChat(record)
	p.group = group
	p.Grouped = group != nil
	p.Columns = 100
	p.tty = tty
	p.pid = cmd.Process.Pid
	p.Status = "running"
	log.Printf("Session %s started tool=%q profile=%q linked=%t pid=%d", p.ID, p.Tool, p.Profile, linkName(a.root, p.Tool, p.Profile), p.pid)
	if parent != nil && !fork {
		parent.CanContinue = false
		parent.CanResumeTerminal = false
		if a.recovery != nil && c.OneShot != nil {
			p.saved = time.Now().UTC()
		}
		a.checkpoint()
	}
	if c.TimeoutMinutes > 0 {
		p.TimeoutMinutes = c.TimeoutMinutes
		delay := time.Duration(c.TimeoutMinutes) * time.Minute
		end := time.Now().UTC().Add(delay)
		p.Deadline = &end
		a.stopAfter(p, delay, false)
	}
	go func() {
		for s := range p.input {
			if _, err := tty.WriteString(s); err != nil {
				return
			}
		}
	}()
	a.cleanup.Add(1)
	go func() {
		defer a.cleanup.Done()
		if costDir != "" {
			defer os.RemoveAll(costDir)
		}
		var usage usageReader
		if parent != nil && parent.ChatState != nil && c.Tool == "Codex" {
			usage.chat.Commands = parent.ChatState.Commands
		}
		acceptThread := func(id string) bool {
			if fork {
				return id != "" && id != thread
			}
			return id != "" && (thread == "" || id == thread)
		}
		buf := make([]byte, 8192)
		for {
			n, err := tty.Read(buf)
			if c.OneShot != nil && (c.Tool == "Synaxis" || c.Tool == "Codex" || c.Tool == "Claude Code" || p.HermesStream) {
				usage.read(c.Tool, buf[:n], err != nil)
			}
			// Disk sync must not hold the agent mutex during terminal bursts.
			chatFailed := chatLog != nil && chatLog.write(buf[:n], false) != nil
			a.Lock()
			if chatFailed {
				p.ChatError = true
				chatLog = nil
			}
			if usage.limits != nil {
				if p.limits == nil {
					p.limits = map[string]claudeLimit{}
				}
				maps.Copy(p.limits, usage.limits)
				usage.limits = nil
			}
			if c.OneShot != nil && (c.Tool == "Claude Code" || usage.chat.Commands != nil || usage.chat.CanFork) {
				p.ChatState = usage.chat.snapshot()
			}
			p.Diagnostic = usage.diagnostic
			if p.ProviderIssue != usage.issue {
				if usage.issue != "" {
					log.Printf("Session %s tool=%q profile=%q provider_issue=%s", p.ID, p.Tool, p.Profile, usage.issue)
				}
				p.ProviderIssue = usage.issue
				p.ProviderIssueAt = nil
				if usage.issue != "" {
					now := time.Now().UTC()
					p.ProviderIssueAt = &now
				}
			}
			if p.archive != nil {
				p.archive.write(buf[:n])
			}
			p.Output = append(p.Output, buf[:n]...)
			a.notify()
			if extra := len(p.Output) - 32768; extra > 0 {
				p.Output = p.Output[extra:]
				p.Offset += int64(extra)
			}
			// Save a handle as soon as a provider acknowledges the turn.
			// Reopening it after a crash always requires a fresh user message.
			if a.recovery != nil && c.TaskID == "" && acceptThread(usage.thread) && (!p.HermesStream || a.hermes.resume) && (p.saved.IsZero() || a.recovery.record && time.Since(p.saved) >= 10*time.Second) {
				p.saved = time.Now().UTC()
				p.thread = usage.thread
				a.checkpoint()
			}
			a.Unlock()
			if err != nil {
				break
			}
		}
		tty.Close()
		var err error
		if rpc != nil {
			err = finishCodex(rpc)
		} else {
			err = cmd.Wait()
		}
		if closeHook != nil {
			closeHook()
		}
		if c.Tool != "Synaxis" {
			usage.totals.EstimatedUSD = hermesCost(costDir)
		}
		defer releaseGroup(group)
		savedChat := chatLog != nil && chatLog.write(nil, true) == nil
		a.Lock()
		defer a.Unlock()
		if p.timer != nil {
			p.timer.Stop()
			p.timer = nil
		}
		if chatLog != nil {
			p.ChatError = !savedChat
			p.ChatSaved = !p.ChatError
		}
		p.Stopping = false
		p.Deadline = nil
		close(p.input)
		if usage.totals != (runUsage{}) {
			p.Usage = &usage.totals
		}
		p.Status = "exited"
		if err != nil {
			p.Status = err.Error()
		}
		if p.stopped != "" {
			p.Status = p.stopped
		}
		if p.HermesStream && p.Status == "exited" && !usage.hermesSuccess {
			p.Status = "incomplete"
		}
		if err != nil && p.stopped == "" && p.Diagnostic.Stage == "" {
			p.Diagnostic = diagnose("process", string(p.Output))
		}
		log.Printf("Session %s finished tool=%q profile=%q status=%q provider_issue=%q stage=%q reason=%q http=%d", p.ID, p.Tool, p.Profile, p.Status, p.ProviderIssue, p.Diagnostic.Stage, p.Diagnostic.Reason, p.Diagnostic.HTTP)
		if p.HermesStream && a.hermes.resume && c.TaskID == "" && p.stopped == "" {
			id := usage.thread
			if !usage.hermesSuccess {
				id = usage.hermesTerminal
			}
			if acceptThread(id) {
				p.thread = id
				p.CanResumeTerminal = true
			}
		}
		if p.Status == "exited" && (!p.HermesStream || a.hermes.resume) && c.TaskID == "" && acceptThread(usage.thread) {
			p.saved = time.Now().UTC()
			p.thread = usage.thread
			if c.Tool == "Synaxis" {
				p.messages = append(p.messages, apiMessage{"assistant", usage.answer.String()})
				if len(p.messages) > 12 {
					p.messages = slices.Clone(p.messages[len(p.messages)-12:])
				}
			}
			p.CanContinue = true
			a.checkpoint()
		} else if !p.saved.IsZero() {
			if p.stopped == "interrupted" && (usage.thread == "" || usage.thread == p.thread) {
				p.CanContinue = true
			} else {
				p.saved = time.Time{}
			}
			a.checkpoint()
		}
		p.CPU = 0
		p.RSS = 0
		a.notify()
	}()
}
func (p *proc) violation() string {
	if p.Limits.Mode != "watchdog" {
		return ""
	}
	if p.Limits.CPUPercent > 0 && p.CPU > float64(p.Limits.CPUPercent) {
		p.cpuOver++
	} else {
		p.cpuOver = 0
	}
	if p.Limits.MemoryMiB > 0 && int64(p.RSS) > int64(p.Limits.MemoryMiB)*1024 {
		p.memOver++
	} else {
		p.memOver = 0
	}
	if p.memOver >= 2 {
		return "memory threshold exceeded"
	}
	if p.cpuOver >= 3 {
		return "CPU threshold exceeded"
	}
	return ""
}

func (a *agent) monitor(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.sample()
		}
	}
}

func (a *agent) sample() {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-axo", "pgid=,pcpu=,rss=")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		log.Printf("resource sampling failed: %v", err)
		out = nil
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
			g, present := groups[p.pid]
			if !present && p.Limits.Mode == "watchdog" {
				p.missing++
				p.cpuOver, p.memOver = 0, 0
				if p.missing >= 3 && p.stopped == "" {
					if err := syscall.Kill(-p.pid, syscall.SIGKILL); err == nil {
						p.stopped = "resource sampling unavailable"
					}
				}
				continue
			}
			p.missing = 0
			p.CPU = g.cpu
			p.RSS = g.rss
			if reason := p.violation(); reason != "" && p.stopped == "" {
				if err := syscall.Kill(-p.pid, syscall.SIGKILL); err == nil {
					p.stopped = reason
				}
			}
		}
	}
}

// Only read Synaxis metadata in direct profile directories.
func (a *agent) machineInfo() *machineInfo {
	info := &machineInfo{Presets: a.presets.names(), MCPServers: a.presets.servers(), Defaults: map[string]map[string]profileDefaults{}, Archived: map[string][]string{}, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Profiles: make(map[string][]string)}
	for _, tool := range a.tools {
		if tool == "Synaxis" {
			info.APIModels = make(map[string]string)
			for name, cfg := range a.apiProfiles {
				info.APIModels[name] = cfg.Model
			}
			info.Profiles[tool] = slices.Sorted(maps.Keys(info.APIModels))
			continue
		}
		dir := filepath.Join(a.root, tool)
		stat, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			info.Profiles[tool] = []string{}
			continue
		}
		if err != nil || !stat.IsDir() {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := []string{}
		for _, entry := range entries {
			if name, ok := strings.CutPrefix(entry.Name(), archivedPrefix); ok && entry.IsDir() && valid.MatchString(name) && len(info.Archived[tool]) < 64 {
				info.Archived[tool] = append(info.Archived[tool], name)
			}
			if entry.IsDir() && valid.MatchString(entry.Name()) {
				names = append(names, entry.Name())
				if d := loadProfileDefaults(filepath.Join(dir, entry.Name()), tool); !reflect.ValueOf(d).IsZero() {
					if info.Defaults[tool] == nil {
						info.Defaults[tool] = map[string]profileDefaults{}
					}
					info.Defaults[tool][entry.Name()] = d
				}
				if len(names) == 64 {
					break
				}
			}
		}
		info.Profiles[tool] = names
	}
	a.addLinks(info)
	for _, tool := range a.tools {
		if name, err := a.localDefault(tool); err == nil && name != "" {
			if info.LocalProfiles == nil {
				info.LocalProfiles = map[string]string{}
			}
			info.LocalProfiles[tool] = name
		}
	}
	return info
}

func worker(name, server, key string, shell, local bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	a := agent{dirty: make(chan struct{}, 1), root: filepath.Join(home, ".synaxis", "profiles")}
	a.links = linkRoot(home, name, server)
	a.presets, err = readPresets(os.Getenv("SYNAXIS_PROFILE_PRESETS_FILE"))
	if err != nil {
		log.Fatal(err)
	}
	a.capacityPath = filepath.Join(home, ".synaxis", "capacity-"+name+".json")
	if err := a.loadCapacity(); err != nil {
		log.Fatal(err)
	}
	if root := os.Getenv("SYNAXIS_WORKSPACE_ROOT"); root != "" {
		if !filepath.IsAbs(root) || !validWorkspace(root) {
			log.Fatal("SYNAXIS_WORKSPACE_ROOT requires an absolute directory")
		}
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			log.Fatal(err)
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			log.Fatal("SYNAXIS_WORKSPACE_ROOT unavailable")
		}
		a.workspaceRoot = resolved
	}
	launchRoot := ""
	if err := checkWorkspaceMode(a.workspaceRoot); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("SYNAXIS_WORKSPACE_STRICT") == "1" {
		launchRoot = a.workspaceRoot
		a.launchRoot, err = os.Open(launchRoot)
		if err != nil {
			log.Fatal(err)
		}
		defer a.launchRoot.Close()
	}
	a.gitMode, err = workspaceGitMode()
	if err != nil {
		log.Fatal(err)
	}
	a.gitSources, err = stageSources(os.Getenv("SYNAXIS_GIT_SOURCES"), a.gitMode)
	if err != nil {
		log.Fatal(err)
	}
	a.gitRemotes, err = trustedRemotes(os.Getenv("SYNAXIS_GIT_REMOTES"), a.gitMode)
	if err != nil {
		log.Fatal(err)
	}
	if a.gitMode != "" {
		if _, err := exec.LookPath("git"); err != nil {
			log.Fatal("Workspace Git requires git on PATH")
		}
	}
	a.groupRoot = os.Getenv("SYNAXIS_CGROUP_ROOT")
	if a.groupRoot != "" {
		if err := probeGroup(a.groupRoot); err != nil {
			log.Fatalf("cgroup probe: %v", err)
		}
		a.mode = "cgroup"
	} else if err := exec.Command("ps", "-axo", "pgid=,pcpu=,rss=").Run(); err == nil {
		a.mode = "watchdog"
	}
	log.Printf("Resource mode: %q", a.mode)
	for _, tool := range []string{"Codex", "Claude Code", "Hermes", "Shell"} {
		if tool == "Shell" && !shell {
			continue
		}
		if _, err := exec.LookPath(binaries[tool]); err == nil {
			a.tools = append(a.tools, tool)
		}
	}
	a.apiProfiles, err = loadAPIProfiles(os.Getenv("SYNAXIS_API_PROFILES"))
	if err != nil {
		log.Fatal(err)
	}
	if len(a.apiProfiles) > 0 {
		a.tools = append(a.tools, "Synaxis")
	}
	log.Printf("%s offers %v", name, a.tools)
	var taskTools []string
	for _, tool := range a.tools {
		if tool == "Hermes" {
			a.hermes = probeHermes()
		}
		if tool != "Shell" {
			taskTools = append(taskTools, tool)
		}
	}
	a.recovery, err = openRecovery(filepath.Join(home, ".synaxis"), os.Getenv("SYNAXIS_RESUME_KEY_FILE"), name, server)
	if err != nil {
		log.Fatal(err)
	}
	if err := a.restore(); err != nil {
		log.Fatal(err)
	}
	rep := Report{Node: Node{ChatPreview: a.canInspectFiles() && previewPort() != "", CanBranch: true, CanForkTurn: true, CanCheckpoint: a.canInspectFiles(), CanAttach: true, CanInspectFiles: a.canInspectFiles(), CanRestoreFiles: a.canRestoreFiles(), CanChatCommands: true, CanWarnHost: true, CanChooseLocalProfile: local, LocalTerminal: local, CanOpenProvider: true, CanJoinCodex: true, CanSetBudgets: true, CanReportIssues: true, ClientBuild: buildRevision, CanScheduleMaintenance: true, CanLimitProfiles: true, CanHandoff: a.gitMode != "", GitMode: a.gitMode, LaunchRoot: launchRoot, CanReview: true, Recovery: a.recovery != nil, CanTimeRuns: true, CanSetDefaults: true, CanEditProfiles: true, CanPurge: true, CanBrowse: a.workspaceRoot != "", HermesStream: a.hermes.stream, CanWatchSignIn: true, CanCheckProfile: true, CanHermesUsage: a.hermes.usage, CanProfileLogin: true, CanAdjust: true, CanRunOnce: true, CanSetWorkDir: true, Name: name, Tools: a.tools, TaskTools: taskTools, LimitMode: a.mode}, Instance: rand.Text()}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if a.recovery != nil && os.Getenv("SYNAXIS_CHAT_HISTORY") == "1" {
		go func() {
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				a.recovery.expireChat()
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	if s, e := installedService(); e == nil && s.name == name && s.server == server {
		exe, _ := os.Executable()
		running, _ := os.Stat(exe)
		installed, _ := os.Stat(s.exe)
		if running != nil && installed != nil && os.SameFile(running, installed) {
			a.harnessPath = harnessPolicy(home, name, server)
			a.updateActions = make(chan string, 1)
			a.pollService(s)
			go a.releaseMonitor(ctx, s, a.updateActions)
			go a.serviceMonitor(ctx, s)
		}
	}
	var closeBroker func()
	if local {
		a.localName, a.localServer = name, strings.TrimRight(server, "/")
		closeBroker, err = a.broker(ctx, socketPath(home, name, server))
		if err != nil {
			if errors.Is(err, syscall.EADDRINUSE) {
				log.Fatal("This client is already running")
			}
			log.Print("Local terminal unavailable: ", err)
			rep.LocalTerminal, rep.CanChooseLocalProfile = false, false
		}
	}
	for _, tool := range a.tools {
		if tool == "Codex" {
			go a.monitorCodex(ctx)
			break
		}
	}
	go a.monitor(ctx)
	go a.monitorHost(ctx, home, name, server)
	url := strings.Replace(strings.TrimRight(server, "/"), "http", "ws", 1) + "/stream/" + name
	for ctx.Err() == nil {
		err := a.stream(ctx, url, key, &rep)
		if ctx.Err() != nil {
			break
		}
		delay := time.Second
		if errors.Is(err, errWorkerCredential) || errors.Is(err, errWorkerProtocol) {
			delay = time.Minute
		}
		log.Printf("Disconnected (%v), retrying in %s", err, delay)
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
	if closeBroker != nil {
		closeBroker()
	}
	a.Lock()
	for _, p := range a.jobs {
		if p.Status == "running" {
			if p.stopped == "" && a.recovery != nil && p.OneShot != nil && !p.saved.IsZero() {
				p.stopped = "interrupted"
			}
			p.kill()
			p.tty.Close()
		}
	}
	a.Unlock()
	done := make(chan struct{})
	go func() { a.cleanup.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		log.Print("session cleanup timed out")
	}
}

var errWorkerCredential = errors.New("client access denied. Check the registered name and credential in Clients. A revoked machine needs a new name")
var errWorkerProtocol = errors.New("incompatible client protocol. Use a client release matching the control plane")

func (a *agent) stream(ctx context.Context, url, key string, rep *Report) error {
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	c, res, err := dialer.DialContext(ctx, url, http.Header{"Authorization": {"Bearer " + key}, protocolHeader: {clientProtocol}})
	if res != nil && err != nil {
		res.Body.Close()
		switch res.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return errWorkerCredential
		case http.StatusUpgradeRequired:
			return errWorkerProtocol
		}
	}
	if err != nil {
		return err
	}
	defer c.Close()
	defer a.disconnectLogin()
	if !supportsProtocol(res.Header.Get(protocolHeader)) {
		return errWorkerProtocol
	}
	a.Lock()
	a.connected = true
	a.Unlock()
	defer func() { a.Lock(); a.connected = false; a.Unlock() }()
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
	var refreshAt time.Time
	send := func() error {
		if time.Now().After(refreshAt) {
			rep.Machine = a.machineInfo()
			a.Lock()
			a.refreshSignIns(rep.Machine, time.Now().UTC())
			a.Unlock()
			refreshAt = time.Now().Add(15 * time.Second)
		}
		a.Lock()
		n := rep.Node
		n.Host = a.host
		n.HarnessUpdaters = a.harnessUpdaters
		n.ClaudeList = slices.Contains(a.tools, "Claude Code")
		n.ChatHistory = a.recovery != nil && a.recovery.extended && os.Getenv("SYNAXIS_CHAT_HISTORY") == "1"
		n.HarnessUpdate = a.harnessResult
		n.HermesStream = a.hermes.stream
		n.HermesACP = a.hermes.stream && a.hermes.resume && os.Getenv("SYNAXIS_HERMES_ACP") == "1"
		n.CanResumeHermes = a.hermes.resume
		n.CanHermesUsage = a.hermes.usage
		n.Update = a.updates
		n.LoadedCodex = a.loadedCodex
		n.Capacity, n.CapacityError = a.capacity, a.capacityError
		n.RecoveryError = a.recoveryError
		n.ProfileResult = a.profileResult
		n.Workspace = a.workspace
		n.Git = a.gitResult
		n.GitRemotes = slices.Sorted(maps.Keys(a.gitRemotes))
		n.Check = a.check
		n.SignIns = a.signIns(rep.Machine)
		for _, p := range a.jobs {
			if p.Tool == "Claude Code" && p.OneShot != nil {
				frame := *p.Session
				frame.ChatLimits = a.claudeWindows(p.Profile, time.Now())
				n.Sessions = append(n.Sessions, &frame)
				continue
			}
			n.Sessions = append(n.Sessions, p.Session)
		}
		frame := *rep
		frame.Pages = a.chatResponse
		a.chatResponse = nil
		frame.CodexCaptions = n.LoadedCodex.captions()
		if a.login != nil {
			f := a.login.frame
			frame.Login = &f
		}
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
					if cmd.Action == "start" || cmd.Action == "profile-login" && cmd.Operation == "begin" || cmd.Action == "edit-profile" {
						refreshAt = time.Time{}
					}
					rep.Ack = cmd.Seq
				}
			}
		case <-ticker.C:
		case <-a.dirty:
			// Coalesce terminal bursts into a single frame.
			time.Sleep(12 * time.Millisecond)
		}
		if err := send(); err != nil {
			return err
		}
	}
}

// Pass each prompt as a literal argument. Neither terminal keystrokes nor
// shell interpolation are involved.
func taskArgs(c Command) ([]string, error)               { return runArgs(c, "") }
func runArgs(c Command, thread string) ([]string, error) { return clientArgs(c, thread, false, "") }
func clientArgs(c Command, thread string, stream bool, costDir string) ([]string, error) {
	if !c.validOpen() || !c.validImage() {
		return nil, fmt.Errorf("invalid conversation mode")
	}
	if c.Open != "" && c.OneShot == nil {
		switch c.Open {
		case "interactive":
			if c.Tool != "Hermes" || !validThread(c.Tool, thread) {
				return nil, fmt.Errorf("invalid interactive resume")
			}
			return []string{"chat", "--resume", thread}, nil
		case "join":
			return []string{"--remote", "unix://", "resume", c.Conversation}, nil
		case "agents":
			return []string{"agents"}, nil
		case "attach":
			return []string{"attach", c.Conversation}, nil
		case "resume":
			if c.Tool == "Hermes" {
				return []string{"chat", "--resume", c.Conversation}, nil
			}
			args := []string{"resume"}
			if c.Tool == "Claude Code" {
				args[0] = "--resume"
			}
			if c.Conversation != "" {
				args = append(args, c.Conversation)
			}
			return args, nil
		}
	}
	if thread != "" && (!validThread(c.Tool, thread) || c.OneShot == nil || c.TaskID != "" || (c.Tool != "Synaxis" && c.Tool != "Codex" && c.Tool != "Claude Code" && !(c.Tool == "Hermes" && stream))) {
		return nil, fmt.Errorf("invalid continuation")
	}
	if c.TaskID == "" && c.OneShot == nil {
		if c.Tool == "Synaxis" {
			return nil, errors.New("API profiles require a prompt")
		}
		return nil, nil
	}
	if (c.TaskID != "" && !valid.MatchString(c.TaskID)) || !validInstruction(c.Input) || !c.OneShot.valid(c.Tool) {
		return nil, fmt.Errorf("invalid run")
	}
	if c.OneShot != nil && c.OneShot.ACP {
		if c.TaskID != "" {
			return nil, fmt.Errorf("ACP is for individual conversations")
		}
		return []string{"acp"}, nil
	}
	if c.OneShot != nil && c.OneShot.Native {
		if c.TaskID != "" {
			return nil, fmt.Errorf("native streaming is for individual conversations")
		}
		return []string{"app-server", "--listen", "stdio://"}, nil
	}
	prompt := "Task:\n" + c.Input
	if name, _ := slash(c.Input); name != "" && c.TaskID == "" && c.OneShot != nil {
		if c.hasMedia() {
			return nil, fmt.Errorf("send commands separately from images")
		}
		switch c.Tool {
		case "Claude Code":
			prompt = c.Input
		case "Codex":
			return nil, fmt.Errorf("Codex commands require App Server")
		case "Hermes":
			return nil, fmt.Errorf("Hermes commands require ACP")
		}
	}
	if c.TaskID != "" {
		prompt = "Delegated task:\n" + c.Input
	}
	var args []string
	switch c.Tool {
	case "Synaxis":
		return []string{"-api-turn"}, nil
	case "Codex":
		args = []string{"exec"}
		if thread != "" {
			args = append(args, "resume")
		}
	case "Claude Code":
		args = []string{"--print"}
		if c.ForkAt != "" && (thread == "" || !threadID.MatchString(c.ForkAt)) {
			return nil, fmt.Errorf("invalid Claude branch point")
		}
		if thread != "" {
			args = append(args, "--resume", thread)
			if c.ForkAt != "" {
				args = append(args, "--fork-session", "--resume-session-at", c.ForkAt)
			}
		}
	case "Hermes":
		args = []string{"chat", "--oneshot"}
		if stream {
			args = append(args, "--format", "stream-json")
			if thread != "" {
				args = append(args, "--resume", thread)
			}
			if costDir != "" {
				args = append(args, "--usage-file", filepath.Join(costDir, "usage.json"))
			}
		}
	default:
		return nil, fmt.Errorf("unsupported task harness")
	}
	if r := c.OneShot; r != nil {
		switch c.Tool {
		case "Codex":
			args = append(args, "--json")
		case "Claude Code":
			args = append(args, "--verbose", "--output-format", "stream-json")
		}
		if r.Model != "" {
			args = append(args, "--model", r.Model)
		}
		if r.Effort != "" {
			args = append(args, "--effort", r.Effort)
		}
	}
	if c.Tool == "Claude Code" && c.hasMedia() {
		return append(args, "--input-format", "stream-json"), nil
	}
	if c.Tool == "Hermes" {
		return append(args, "--query", prompt), nil
	}
	if c.Tool == "Codex" && c.hasMedia() {
		prompt = "-"
	}
	if thread != "" && c.Tool == "Codex" {
		return append(args, "--", thread, prompt), nil
	}
	return append(args, "--", prompt), nil
}

func (p *proc) adjust(change adjustment, mode string) {
	p.ControlError = "Adjustment unavailable"
	if !change.allowed(p.Session, mode) {
		return
	}
	if change.Field == "columns" {
		if err := setColumns(p.tty, change.Value); err != nil {
			return
		}
		p.Columns = change.Value
	} else {
		if mode == "cgroup" && updateGroup(p.group, change) != nil {
			return
		}
		p.Limits.Mode = mode
		if change.Field == "cpu" {
			p.Limits.CPUPercent = change.Value
			p.cpuOver = 0
		} else {
			p.Limits.MemoryMiB = change.Value
			p.memOver = 0
		}
		if p.Limits.CPUPercent == 0 && p.Limits.MemoryMiB == 0 {
			p.Limits = Limits{}
		}
	}
	p.ControlError = ""
}

func (a *agent) loadCapacity() error {
	if err := os.MkdirAll(filepath.Dir(a.capacityPath), 0700); err != nil {
		return err
	}
	a.capacity = &launchPolicy{Limit: 12}
	data, err := os.ReadFile(a.capacityPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(data, &a.capacity) != nil || !a.capacity.valid() {
		return fmt.Errorf("invalid launch settings in %s", a.capacityPath)
	}
	return nil
}

// Pipe the entire multimodal message on stdin. No path, prompt or image bytes
// are placed in process arguments or written to a temporary image file.
func claudeImageTurn(c Command) string {
	blocks := []rpcMap{}
	for _, a := range c.media() {
		switch a.Kind {
		case "text":
			blocks = append(blocks, rpcMap{"type": "text", "text": a.text()})
		case "pdf":
			blocks = append(blocks, rpcMap{"type": "document", "title": a.Name, "source": rpcMap{"type": "base64", "media_type": "application/pdf", "data": a.Data}})
		case "image":
			media, data, _ := strings.Cut(a.Data, ";base64,")
			blocks = append(blocks, rpcMap{"type": "image", "source": rpcMap{"type": "base64", "media_type": strings.TrimPrefix(media, "data:"), "data": data}})
		}
	}
	blocks = append(blocks, rpcMap{"type": "text", "text": "Task:\n" + c.Input})
	raw, _ := json.Marshal(rpcMap{"type": "user", "message": rpcMap{"role": "user", "content": blocks}})
	return string(raw) + "\n"
}
