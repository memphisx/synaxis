package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var buildRevision = "development"

func printVersion() {
	fmt.Println("Synaxis", buildRevision)
}

func validWorkspace(dir string) bool {
	return dir == "" || (filepath.IsAbs(dir) && len(dir) <= 4096 && !strings.ContainsAny(dir, "\x00\n\r"))
}

// Early feedback only. The worker also checks the actual directory at launch.
func workspaceAllowed(base, path string) bool {
	if !validWorkspace(path) {
		return false
	}
	if base == "" || path == "" || base == path {
		return true
	}
	if !filepath.IsAbs(base) || filepath.Clean(path) != path {
		return false
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// A nil OneShot keeps the existing interactive terminal contract.
type runOptions struct {
	ACP           bool `json:",omitempty"`
	Native        bool `json:",omitempty"`
	Model, Effort string
	Review        bool `json:",omitempty"`
}

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$`)

func (r *runOptions) valid(tool string) bool {
	if r == nil {
		return true
	}
	if r.ACP && (tool != "Hermes" || r.Model != "" || r.Effort != "") {
		return false
	}
	if r.Native && tool != "Codex" || r.Review && tool != "Claude Code" && !r.Native {
		return false
	}
	if r.Model != "" && !modelID.MatchString(r.Model) {
		return false
	}
	switch tool {
	case "Codex", "Claude Code":
		return r.Effort == "" || r.Effort == "low" || r.Effort == "medium" || r.Effort == "high" || r.Effort == "xhigh" || r.Effort == "max" && tool == "Claude Code"
	case "Hermes", "Synaxis":
		return r.Effort == ""
	}
	return false
}

// Absent measurements stay distinct from a reported zero.
type runUsage struct {
	EstimatedUSD                      *float64 `json:",omitempty"`
	Input, Output, Cached, CacheWrite *int64   `json:",omitempty"`
	USD                               *float64 `json:",omitempty"`
}

type permissionRequest struct {
	Question bool     `json:",omitempty"`
	Multiple bool     `json:",omitempty"`
	Choices  []string `json:",omitempty"`

	ID, Tool, Input, CWD string
	Expires              time.Time
}
type permissionDecision struct {
	Tool, Decision string
	At             time.Time
}

const maxRunMinutes = 7 * 24 * 60

type ProjectCapture struct {
	ID             string
	Count, Skipped int
	At             time.Time
}
type Session struct {
	Capture      *ProjectCapture   `json:",omitempty"`
	BranchedFrom string            `json:",omitempty"`
	ChatState    *chatState        `json:",omitempty"`
	ChatLimits   []quotaWindow     `json:",omitempty"`
	Diagnostic   sessionDiagnostic `json:",omitzero"`
	ChatSaved    bool              `json:",omitempty"`
	ChatError    bool              `json:",omitempty"`
	CodexThread  string            `json:",omitempty"`

	ProviderIssueAt           *time.Time          `json:",omitempty"`
	ProviderIssue             string              `json:",omitempty"`
	TimeoutMinutes            int                 `json:",omitempty"`
	Deadline                  *time.Time          `json:",omitempty"`
	Stopping                  bool                `json:",omitempty"`
	Permission                *permissionRequest  `json:",omitempty"`
	LastPermission            *permissionDecision `json:",omitempty"`
	Recovered                 bool                `json:",omitempty"`
	HermesStream              bool                `json:",omitempty"`
	Parent                    string              `json:",omitempty"`
	CanResumeTerminal         bool                `json:",omitempty"`
	CanContinue               bool                `json:",omitempty"`
	Usage                     *runUsage           `json:",omitempty"`
	Columns                   int                 `json:",omitempty"`
	Grouped                   bool                `json:",omitempty"`
	ControlError              string              `json:",omitempty"`
	OneShot                   *runOptions         `json:",omitempty"`
	WorkDir                   string              `json:",omitempty"`
	Limits                    Limits
	Alert                     string `json:"-"`
	ID, Tool, Profile, Status string
	CPU                       float64
	RSS                       int
	Output                    []byte
	Offset                    int64
}

var providerID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,47}$")

type profileDefaults struct {
	StatusProvider string   `json:",omitempty"`
	WatchSignIn    bool     `json:",omitempty"`
	MCPServers     []string `json:",omitempty"`
	Preset         string   `json:",omitempty"`
	Description    string
	Model          string
	Effort         string
	Color          string
	CPUPercent     int
	MemoryMiB      int
}

func (d profileDefaults) available(m *machineInfo, tool string) bool {
	if d.Preset != "" && (m == nil || !slices.Contains(m.Presets[tool], d.Preset)) {
		return false
	}
	for _, name := range d.MCPServers {
		if m == nil || !slices.Contains(m.MCPServers[tool], name) {
			return false
		}
	}
	return true
}
func (d profileDefaults) valid(tool string) bool {
	if d.StatusProvider != "" && (tool != "Hermes" || !providerID.MatchString(d.StatusProvider)) {
		return false
	}
	if d.WatchSignIn && tool != "Codex" && tool != "Claude Code" && d.StatusProvider == "" {
		return false
	}
	if len(d.MCPServers) > 8 || len(d.MCPServers) > 0 && tool != "Codex" && tool != "Claude Code" {
		return false
	}
	for i, name := range d.MCPServers {
		if !valid.MatchString(name) || name == d.Preset || slices.Contains(d.MCPServers[:i], name) {
			return false
		}
	}
	return (d.Preset == "" || valid.MatchString(d.Preset)) && len(d.Description) <= 240 && !strings.ContainsAny(d.Description, "\x00\r\n") &&
		slices.Contains([]string{"", "Blue", "Teal", "Purple", "Amber", "Rose"}, d.Color) &&
		(&runOptions{Model: d.Model, Effort: d.Effort}).valid(tool) &&
		d.CPUPercent >= 0 && d.CPUPercent <= 102400 && d.MemoryMiB >= 0 && d.MemoryMiB <= 16777216
}

type machineInfo struct {
	APIModels     map[string]string                     `json:",omitempty"`
	MCPServers    map[string][]string                   `json:",omitempty"`
	Presets       map[string][]string                   `json:",omitempty"`
	LocalProfiles map[string]string                     `json:",omitempty"`
	Links         map[string]map[string]string          `json:",omitempty"`
	Defaults      map[string]map[string]profileDefaults `json:",omitempty"`
	Archived      map[string][]string                   `json:",omitempty"`
	OS, Arch      string
	CPUs          int
	Profiles      map[string][]string
}

type toolOptions struct {
	AppServer       bool     `json:",omitempty"`
	ForkSession     bool     `json:",omitempty"`
	ImageStream     bool     `json:",omitempty"`
	PartialMessages bool     `json:",omitempty"`
	Models          []string `json:",omitempty"`
	Efforts         []string `json:",omitempty"`
}
type networkRate struct{ Receive, Send uint64 }
type gpuUsage struct {
	NVIDIA      bool `json:",omitempty"`
	Card        int
	Busy        int
	Used, Total uint64
}
type hostSample struct {
	Stamp    time.Time
	CPU, RAM *float64
	GPU      *int `json:",omitempty"`
}

// All devices report utilization as percentages. Retain the busiest device
// per sample so an idle second GPU cannot dilute a saturation spike.
func hostPoint(h *hostUsage) hostSample {
	sample := hostSample{Stamp: h.Sampled.UTC(), CPU: h.CPU}
	if h.Memory > 0 && h.Available <= h.Memory {
		ram := 100 * (1 - float64(h.Available)/float64(h.Memory))
		sample.RAM = &ram
	}
	for _, g := range h.GPUs {
		if g.Busy >= 0 && g.Busy <= 100 && (sample.GPU == nil || g.Busy > *sample.GPU) {
			busy := g.Busy
			sample.GPU = &busy
		}
	}
	return sample
}

// Worker heartbeats and terminal writes repeat the same host snapshot.
// Never mutate a slice already handed to a dashboard writer.
func recentHost(rows []hostSample, h *hostUsage) []hostSample {
	if h == nil || h.Sampled.IsZero() {
		return rows
	}
	if len(rows) > 0 && rows[len(rows)-1].Stamp.Equal(h.Sampled) {
		return rows
	}
	rows = rows[max(0, len(rows)-59):]
	next := make([]hostSample, 0, len(rows)+1)
	for _, r := range rows {
		if r.Stamp.Before(h.Sampled) && h.Sampled.Sub(r.Stamp) < 10*time.Minute {
			next = append(next, r)
		}
	}
	return append(next, hostPoint(h))
}

type hostUsage struct {
	Recent     []hostSample `json:",omitempty"`
	Trend      []hostSample `json:",omitempty"`
	TrendError bool         `json:",omitempty"`
	GPUs       []gpuUsage   `json:",omitempty"`
	Uptime     uint64       `json:",omitempty"`
	Load       *[3]float64  `json:",omitempty"`
	Sampled    time.Time    `json:",omitzero"`
	Network    *networkRate `json:",omitempty"`

	Options                       map[string]toolOptions `json:",omitempty"`
	CPU                           *float64               `json:",omitempty"`
	Memory, Available, Disk, Free uint64
	Versions                      map[string]string `json:",omitempty"`
}
type quotaWindow struct {
	Observed      time.Time `json:",omitzero"`
	Label         string    `json:",omitempty"`
	Minutes, Used int
	Reset         time.Time `json:",omitzero"`
}
type profileCheck struct {
	Expires              time.Time     `json:",omitzero"`
	Since                time.Time     `json:",omitzero"`
	Models               []string      `json:",omitempty"`
	Quotas               []quotaWindow `json:",omitempty"`
	Tool, Profile, State string
	At                   time.Time
}
type workspaceEntry struct {
	Name string
	Git  bool
}
type gitCheckout struct {
	Path, Branch, Head string
}
type gitResult struct {
	BranchTips                                                                   []gitCheckout `json:",omitempty"`
	CanClone                                                                     bool          `json:",omitempty"`
	CanImport                                                                    bool          `json:",omitempty"`
	SessionID                                                                    string        `json:",omitempty"`
	Repository                                                                   string        `json:",omitempty"`
	Checkouts                                                                    []gitCheckout `json:",omitempty"`
	Conflicts                                                                    string        `json:",omitempty"`
	Request, Path, Error, Head, Branch, Status, Branches, History, Diff, Created string
	Partial, CanCreate                                                           bool
}

var commitID = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")
var treeName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$")

func (c Command) validGit(mode, root string) bool {
	if !valid.MatchString(c.ID) || root == "" || c.WorkDir == "" || !workspaceAllowed(root, c.WorkDir) {
		return false
	}
	switch c.Operation {
	case "stage-diff":
		return mode == "worktree" && c.Parent != "" && commitID.MatchString(c.RequestID)
	case "status", "diff":
		return mode == "read" || mode == "worktree"
	case "clone-remote":
		return mode == "worktree" && root == c.WorkDir && treeName.MatchString(c.NewName) && c.Parent == ""
	case "branch-worktree":
		return mode == "worktree" && root != c.WorkDir && treeName.MatchString(c.NewName) && commitID.MatchString(c.RequestID) && commitID.MatchString(c.BaseCommit) && len(c.BranchRef) > 0 && len(c.BranchRef) <= 255 && c.Parent == ""
	case "worktree", "stage-worktree", "clone-local":
		return mode == "worktree" && root != c.WorkDir && treeName.MatchString(c.NewName) && commitID.MatchString(c.RequestID)
	}
	return false
}

type workspacePage struct {
	Repository                     bool `json:",omitempty"`
	Request, Path, Relative, Error string
	Dirs                           []workspaceEntry
	Partial                        bool
}
type profileResult struct{ Request, Error string }
type maintenanceWindow struct{ Start, End time.Time }
type launchPolicy struct {
	Warnings    *hostLimits        `json:",omitempty"`
	HostUSD     float64            `json:",omitempty"`
	ProfileUSD  float64            `json:",omitempty"`
	Group       string             `json:",omitempty"`
	Maintenance *maintenanceWindow `json:",omitempty"`
	PerProfile  int                `json:",omitempty"`
	Limit       int
	Drain       bool
}

func (l *launchPolicy) valid() bool {
	if l == nil || !l.Warnings.valid() || l.Group != "" && !valid.MatchString(l.Group) {
		return false
	}
	if m := l.Maintenance; m != nil && (m.Start.IsZero() || !m.End.After(m.Start) || m.End.Sub(m.Start) > 31*24*time.Hour) {
		return false
	}
	return l.HostUSD >= 0 && l.HostUSD <= 1e9 && l.ProfileUSD >= 0 && l.ProfileUSD <= 1e9 && l.Limit >= 1 && l.Limit <= 12 && l.PerProfile >= 0 && l.PerProfile <= 12
}

func (l *launchPolicy) blockedAt(now time.Time) bool {
	if !l.valid() || l.Drain {
		return true
	}
	m := l.Maintenance
	return m != nil && !now.Before(m.Start) && now.Before(m.End)
}

// Loaded provider threads are observations, not worker jobs or admission slots.
type codexThread struct {
	title, dir string

	ID, Profile, State string
	Updated            int64 `json:",omitempty"`
}
type codexCaption struct{ Title, Folder string }

func (i *codexInventory) find(profile, id string) *codexThread {
	if i != nil {
		for n := range i.Threads {
			r := &i.Threads[n]
			if r.Profile == profile && r.ID == id {
				return r
			}
		}
	}
	return nil
}

type codexInventory struct {
	Threads []codexThread
	Partial bool `json:",omitempty"`
}
type Node struct {
	ChatPreview     bool           `json:",omitempty"`
	CanCheckpoint   bool           `json:",omitempty"`
	CanBranch       bool           `json:",omitempty"`
	CanForkTurn     bool           `json:",omitempty"`
	CanRestoreFiles bool           `json:",omitempty"`
	CanAttach       bool           `json:",omitempty"`
	CanInspectFiles bool           `json:",omitempty"`
	CanChatCommands bool           `json:",omitempty"`
	ClaudeList      bool           `json:",omitempty"`
	HermesACP       bool           `json:",omitempty"`
	CanResumeHermes bool           `json:",omitempty"`
	HarnessUpdaters []string       `json:",omitempty"`
	HarnessUpdate   *harnessUpdate `json:",omitempty"`

	ChatHistory  bool          `json:",omitempty"`
	Rollout      *rollout      `json:",omitempty"`
	Update       *updateStatus `json:",omitempty"`
	CanWarnHost  bool          `json:",omitempty"`
	HostWarnings []string      `json:",omitempty"`
	CanJoinCodex bool          `json:",omitempty"`

	LoadedCodex            *codexInventory `json:",omitempty"`
	CanChooseLocalProfile  bool            `json:",omitempty"`
	LocalTerminal          bool            `json:",omitempty"`
	CanOpenProvider        bool            `json:",omitempty"`
	CanSetBudgets          bool            `json:",omitempty"`
	CanReportIssues        bool            `json:",omitempty"`
	ClientBuild            string          `json:",omitempty"`
	ServerBuild            string          `json:",omitempty"`
	CanScheduleMaintenance bool            `json:",omitempty"`

	CanPurge         bool                     `json:",omitempty"`
	CanLimitProfiles bool                     `json:",omitempty"`
	Capacity         *launchPolicy            `json:",omitempty"`
	CapacityError    bool                     `json:",omitempty"`
	CanTimeRuns      bool                     `json:",omitempty"`
	CanHandoff       bool                     `json:",omitempty"`
	GitRemotes       []string                 `json:",omitempty"`
	GitMode          string                   `json:",omitempty"`
	Git              *gitResult               `json:",omitempty"`
	LaunchRoot       string                   `json:",omitempty"`
	CanReview        bool                     `json:",omitempty"`
	Recovery         bool                     `json:",omitempty"`
	RecoveryError    bool                     `json:",omitempty"`
	Labels           map[string]*sessionLabel `json:",omitempty"`
	CanSetDefaults   bool                     `json:",omitempty"`
	CanEditProfiles  bool                     `json:",omitempty"`
	ProfileResult    *profileResult           `json:",omitempty"`
	CanBrowse        bool                     `json:",omitempty"`
	Workspace        *workspacePage           `json:",omitempty"`
	HermesStream     bool                     `json:",omitempty"`
	CanWatchSignIn   bool                     `json:",omitempty"`
	SignIns          []profileCheck           `json:",omitempty"`
	Check            *profileCheck            `json:",omitempty"`
	CanProfileLogin  bool                     `json:",omitempty"`
	CanHermesUsage   bool                     `json:",omitempty"`
	CanCheckProfile  bool                     `json:",omitempty"`
	CanAdjust        bool                     `json:",omitempty"`
	Host             *hostUsage               `json:",omitempty"`
	CanRunOnce       bool                     `json:",omitempty"`
	CanSetWorkDir    bool                     `json:",omitempty"`
	Machine          *machineInfo             `json:",omitempty"`
	Activity         map[string]activityView  `json:",omitempty"`
	TaskTools        []string
	LimitMode        string
	Pushover         bool
	Alerts           map[string]string
	HistoryError     bool
	Online           bool
	Name             string
	Tools            []string
	Sessions         []*Session
	Seen             time.Time
}

func (s *Session) followUp(c Command) (Command, bool) {
	if c.ForkAt != "" {
		if c.Open != "" || s.OneShot == nil || c.hasMedia() || strings.HasPrefix(strings.TrimSpace(c.Input), "/") {
			return Command{}, false
		}
		switch s.Tool {
		case "Claude Code":
			if !threadID.MatchString(c.ForkAt) {
				return Command{}, false
			}
		case "Hermes":
			if c.ForkAt != "latest" || !s.OneShot.ACP || s.ChatState == nil || !s.ChatState.CanFork {
				return Command{}, false
			}
		case "Synaxis":
			if c.ForkAt != "latest" {
				return Command{}, false
			}
		default:
			return Command{}, false
		}
	}
	if c.Open == "interactive" {
		if !c.validOpen() || !s.CanResumeTerminal || s.Tool != "Hermes" || !s.HermesStream || s.OneShot == nil || s.Status == "running" || s.ID != c.Parent {
			return Command{}, false
		}
		return Command{Action: "start", Open: c.Open, Node: c.Node, ID: c.ID, Parent: s.ID, Tool: s.Tool, Profile: s.Profile, WorkDir: s.WorkDir, Limits: s.Limits, TimeoutMinutes: s.TimeoutMinutes}, true
	}
	if c.hasMedia() && !c.supportsMedia(s.Tool, s.OneShot) {
		return Command{}, false
	}
	if !s.CanContinue || (s.Status != "exited" && !(s.Recovered && s.Status == "interrupted")) || s.OneShot == nil || (s.Tool != "Synaxis" && s.Tool != "Codex" && s.Tool != "Claude Code" && !(s.Tool == "Hermes" && s.HermesStream)) || c.Parent != s.ID || c.TaskID != "" || !validInstruction(c.Input) {
		return Command{}, false
	}
	opts := s.OneShot
	if c.NextModel != nil || c.NextEffort != nil {
		if s.Tool != "Codex" && s.Tool != "Claude Code" {
			return Command{}, false
		}
		changed := *opts
		if c.NextModel != nil {
			changed.Model = *c.NextModel
		}
		if c.NextEffort != nil {
			changed.Effort = *c.NextEffort
		}
		if !changed.valid(s.Tool) {
			return Command{}, false
		}
		opts = &changed
	}
	return Command{Action: "start", Node: c.Node, ID: c.ID, Parent: s.ID, ForkAt: c.ForkAt, Attachments: c.Attachments, Image: c.Image, Input: c.Input, Tool: s.Tool, Profile: s.Profile, WorkDir: s.WorkDir, Limits: s.Limits, TimeoutMinutes: s.TimeoutMinutes, OneShot: opts, NextModel: c.NextModel, NextEffort: c.NextEffort}, true
}

func (c Command) validProfileEdit() bool {
	if c.Tool == "Synaxis" || c.Tool == "Shell" || binaries[c.Tool] == "" || !valid.MatchString(c.Profile) || !valid.MatchString(c.ID) {
		return false
	}
	if c.Operation == "defaults" {
		return c.Defaults != nil && c.Defaults.valid(c.Tool) && c.NewName == ""
	}
	if c.Defaults != nil {
		return false
	}
	switch c.Operation {
	case "purge":
		return c.NewName == "" && c.ConfirmProfile == c.Profile
	case "create", "archive", "restore", "local-default", "local-reset":
		return c.NewName == ""
	case "rename":
		return valid.MatchString(c.NewName) && !strings.EqualFold(c.Profile, c.NewName)
	}
	return false
}

var threadID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func (c Command) validOpen() bool {
	if c.Open == "interactive" {
		return valid.MatchString(c.Parent) && c.Conversation == "" && c.Input == "" && !c.hasMedia() && c.OneShot == nil && c.TaskID == ""
	}
	if c.Open == "" {
		return c.Conversation == ""
	}
	if c.Tool == "Hermes" {
		return c.Open == "resume" && validThread(c.Tool, c.Conversation) && c.Parent == "" && c.TaskID == ""
	}
	if c.Tool != "Claude Code" && c.Tool != "Codex" || c.Parent != "" || c.TaskID != "" {
		return false
	}
	switch c.Open {
	case "join":
		return c.Tool == "Codex" && c.OneShot == nil && threadID.MatchString(c.Conversation)
	case "resume":
		return (c.Conversation == "" && c.OneShot == nil) || threadID.MatchString(c.Conversation)
	case "agents":
		return c.Conversation == "" && c.OneShot == nil
	case "attach":
		return c.Tool == "Claude Code" && c.OneShot == nil && valid.MatchString(c.Conversation) && !strings.HasPrefix(c.Conversation, "-")
	}
	return false
}

type Command struct {
	ForkAt                                 string           `json:",omitempty"`
	NextEffort                             *string          `json:",omitempty"`
	Hunk                                   []int            `json:",omitempty"`
	Version, Expected                      string           `json:",omitempty"`
	Attachments                            []chatAttachment `json:",omitempty"`
	NextModel                              *string          `json:",omitempty"`
	Batch                                  *rollout         `json:",omitempty"`
	BranchRef                              string           `json:",omitempty"`
	Image                                  string           `json:",omitempty"`
	Open                                   string           `json:",omitempty"`
	Conversation                           string           `json:",omitempty"`
	RetryStage                             bool             `json:",omitempty"`
	ConfirmProfile                         string           `json:",omitempty"`
	Capacity                               *launchPolicy    `json:",omitempty"`
	TimeoutMinutes                         int              `json:",omitempty"`
	Defaults                               *profileDefaults `json:",omitempty"`
	SourceTask                             string           `json:",omitempty"`
	BaseCommit                             string           `json:",omitempty"`
	RequestID                              string           `json:",omitempty"`
	Label                                  *sessionLabel    `json:",omitempty"`
	Operation                              string           `json:",omitempty"`
	NewName                                string           `json:",omitempty"`
	Parent                                 string           `json:",omitempty"`
	Adjustment                             adjustment
	OneShot                                *runOptions `json:",omitempty"`
	WorkDir                                string      `json:",omitempty"`
	Activity                               activitySettings
	QuietSince                             time.Time
	Supervisor                             *supervision `json:",omitempty"`
	TaskID                                 string
	Limits                                 Limits
	Watch                                  bool
	Node, Action, ID, Tool, Profile, Input string
	Seq                                    int
}

// Private login output travels only on the authenticated worker stream and
// owner POSTs holding the flow ID. Keep it out of Node and dashboard snapshots.
type loginFrame struct {
	Verification string `json:",omitempty"`
	ID, State    string
	Output       []byte `json:",omitempty"`
}
type Report struct {
	Pages         []*chatPage             `json:",omitempty"`
	CodexCaptions map[string]codexCaption `json:",omitempty"`

	Login *loginFrame `json:",omitempty"`

	Node
	Ack      int
	Instance string
}
type peer struct {
	pages    []*chatPage
	recent   []hostSample
	captions map[string]codexCaption

	login      *loginFrame
	loginUntil time.Time

	connection   string
	observations map[string]*observation
	Node
	instance  string
	seq       int
	queue     []Command
	taskRetry bool
}

var valid = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")
var binaries = map[string]string{"Synaxis": "builtin", "Codex": "codex", "Claude Code": "claude", "Hermes": "hermes", "Shell": "/bin/sh"}

func authorized(r *http.Request, key string) bool {
	return len(key) >= 24 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}
func hub(admin string, keys map[string]string) http.Handler {
	h, _ := openHistory("", keys)
	return hubWithHistory(admin, keys, h)
}
func hubWithHistory(admin string, keys map[string]string, h *history) http.Handler {
	return hubWithBoard(admin, keys, h, nil)
}
func hubWithBoard(admin string, keys map[string]string, h *history, b *board) http.Handler {
	if b != nil {
		b.history = h
	}
	return newHub(admin, keys, h, b, map[string]*peer{}, map[string]time.Time{}).handler
}

type hubView struct {
	handler  http.Handler
	accept   func(string, Report, bool) bool
	snapshot func() (map[string]Node, <-chan struct{})
}

func newHub(admin string, keys map[string]string, h *history, b *board, peers map[string]*peer, retry map[string]time.Time) *hubView {
	mux := http.NewServeMux()
	mu := &h.mu
	if b != nil {
		mux.HandleFunc("GET /tasks/{client}/agents", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			actor := r.PathValue("client")
			if !authorized(r, b.keys[actor]) {
				w.WriteHeader(401)
				return
			}
			mu.Lock()
			result := directory(b.keys, peers, actor, time.Now())
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(result)
		})
	}
	changed := make(chan struct{})
	commands := make(chan struct{})
	enqueue := func(p *peer, c Command) error {
		c.Seq = p.seq + 1
		if err := h.stage(p.instance, c); err != nil {
			return err
		}
		p.seq = c.Seq
		p.queue = append(p.queue, c)
		close(commands)
		commands = make(chan struct{})
		return nil
	}
	snapshot := func() (map[string]Node, <-chan struct{}) {
		mu.Lock()
		defer mu.Unlock()
		nodes := map[string]Node{}
		var first string
		for k, p := range peers {
			if h.pairs.revoked(k) {
				continue
			}
			n := p.Node
			if first == "" || k < first {
				first = k
			}
			if n.Host != nil {
				host := *n.Host
				host.Recent = p.recent
				n.Host = &host
			}
			n.ServerBuild = buildRevision
			n.Labels = map[string]*sessionLabel{}
			n.Pushover = h.enabled
			n.Alerts = make(map[string]string)
			n.Activity = make(map[string]activityView)
			for _, r := range h.rows[k] {
				if r.Label != nil && slices.ContainsFunc(n.Sessions, func(s *Session) bool { return s.ID == r.ID }) {
					n.Labels[r.ID] = r.Label
				}
				if r.Activity != nil {
					if o := p.observations[r.ID]; o != nil && r.Status == "running" {
						v := o.view(r.Activity)
						v.PossibleInput = v.Attention && inputHint(n.Sessions, r.ID)
						n.Activity[r.ID] = v
					}
				}
				if r.Alert != "" {
					n.Alerts[r.ID] = r.Alert
				}
			}
			n.Online = time.Since(n.Seen) < 5*time.Second
			nodes[k] = n
		}
		if first != "" && h.rollout != nil {
			n := nodes[first]
			n.Rollout = h.rollout
			nodes[first] = n
		}
		return nodes, changed
	}
	mux.HandleFunc("GET /mobile-alerts", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, admin) {
			w.WriteHeader(401)
			return
		}
		mu.Lock()
		events := mobileEvents(h.rows)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(events)
	})
	mux.HandleFunc("GET /history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !authorized(r, admin) {
			w.WriteHeader(401)
			return
		}
		if host := r.URL.Query().Get("metrics"); host != "" {
			h.serveMetrics(w, keys, host)
			return
		}
		mu.Lock()
		data, err := json.Marshal(h.rows)
		mu.Unlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) { dashboard(w, r, admin, snapshot) })
	accept := func(name string, report Report, delta bool) bool {
		if report.Instance == "" || len(report.Sessions) > 12 {
			return false
		}
		for _, s := range report.Sessions {
			if s == nil || !valid.MatchString(s.ID) || s.Offset < 0 || s.Offset > 1<<60 || len(s.Output) > 32768 {
				return false
			}
		}
		mu.Lock()
		defer mu.Unlock()
		p := peers[name]
		reconcile := p == nil || p.instance != report.Instance || !sameLifecycle(p.Sessions, report.Sessions) || len(p.queue) > 0 || p.taskRetry
		fresh := p == nil || p.instance != report.Instance
		if fresh {
			prior := p
			p = h.restore(name, report)
			if prior != nil {
				p.recent = prior.recent
				p.HostWarnings = prior.HostWarnings
			}
		}
		if len(p.queue) > 0 {
			for _, cmd := range p.queue {
				if cmd.Action == "start" && cmd.Watch {
					for _, s := range report.Sessions {
						if s.ID == cmd.ID {
							s.Alert = "watching"
						}
					}
				}
			}
		}
		if fresh || !sameLifecycle(p.Sessions, report.Sessions) || (!retry[name].IsZero() && time.Now().After(retry[name])) {
			if err := h.observe(name, report.Sessions, time.Now().UTC()); err != nil {
				log.Printf("history for %s: %v", name, err)
				retry[name] = time.Now().Add(10 * time.Second)
			} else {
				delete(retry, name)
			}
		}
		report.HistoryError = !retry[name].IsZero()
		if !report.HistoryError {
			if err := h.acknowledge(name, report); err != nil {
				log.Printf("acknowledge %s: %v", name, err)
				return false
			}
		}
		peers[name] = p
		if delta {
			mergeOutput(p.Node, report.Node)
		}
		if p.login != nil {
			if time.Now().After(p.loginUntil) {
				p.login = nil
			} else if f := report.Login; f != nil && f.ID == p.login.ID && len(f.Output) <= 65536 {
				p.login = f
				if f.State != "running" {
					p.login.Output = nil
				}
			}
		}
		p.pages = livePages(p.pages)
		for _, page := range report.Pages {
			if page != nil && len(page.Data) <= chatBlock && len(page.Prompt) <= 8192 && valid.MatchString(page.Request) && valid.MatchString(page.ID) {
				page.Until = time.Now().Add(20 * time.Second)
				p.pages = appendPage(p.pages, page)
			}
		}
		p.captions = report.CodexCaptions
		if host := report.Host; host != nil && !host.Sampled.IsZero() && (len(p.recent) == 0 || !p.recent[len(p.recent)-1].Stamp.Equal(host.Sampled)) {
			p.recent = recentHost(p.recent, host)
			if err := h.recordHost(name, p.recent[len(p.recent)-1], time.Now()); err != nil {
				host.TrendError = true
				log.Printf("record host metrics for %s: %v", name, err)
			}
		}
		h.samplePressure(name, p, &report.Node)
		report.Node.Rollout = nil
		p.Node = report.Node
		p.Name = name
		p.Seen = time.Now()
		if err := h.sampleActivity(p, p.Seen.UTC()); err != nil {
			log.Printf("activity for %s: %v", name, err)
			retry[name] = time.Now().Add(10 * time.Second)
			p.HistoryError = true
		}
		for len(p.queue) > 0 && p.queue[0].Seq <= report.Ack {
			p.queue = p.queue[1:]
		}
		if err := h.advanceRollout(name, p, enqueue); err != nil {
			return false
		}
		if b != nil && reconcile {
			err := b.reconcile(name, p.Sessions, p.queue)
			p.taskRetry = err != nil
			if err != nil {
				log.Printf("updating task for %s: %v", name, err)
			}
		}
		if b != nil {
			launches, err := b.advance(name, p, h.rows[name])
			if err != nil {
				log.Printf("scheduled work for %s: %v", name, err)
			}
			for _, launch := range launches {
				if err := enqueue(p, launch); err != nil {
					p.taskRetry = true
					log.Printf("queue scheduled work: %v", err)
				}
			}
		}
		close(changed)
		changed = make(chan struct{})
		return true
	}
	pending := func(name string) ([]Command, <-chan struct{}) {
		mu.Lock()
		defer mu.Unlock()
		if p := peers[name]; p != nil {
			return append([]Command(nil), p.queue...), commands
		}
		return nil, commands
	}
	mux.HandleFunc("GET /stream/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !h.pairs.allows(r, name, keys) {
			w.WriteHeader(401)
			return
		}
		first := true
		ready := make(chan struct{})
		clientStream(w, r, func(report Report) bool {
			if !h.pairs.allows(r, name, keys) || !accept(name, report, !first) {
				return false
			}
			if first {
				close(ready)
				first = false
			}
			return true
		}, func() ([]Command, <-chan struct{}) {
			select {
			case <-ready:
				if !h.pairs.allows(r, name, keys) {
					return nil, nil
				}
				return pending(name)
			default:
				return nil, ready
			}
		})
	})
	mux.HandleFunc("POST /sync/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !h.pairs.allows(r, name, keys) {
			w.WriteHeader(401)
			return
		}
		var report Report
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&report) != nil || !accept(name, report, false) {
			w.WriteHeader(400)
			return
		}
		queue, _ := pending(name)
		json.NewEncoder(w).Encode(queue)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !authorized(r, admin) {
			w.WriteHeader(401)
			return
		}
		if r.Method == "GET" {
			nodes, _ := snapshot()
			data, _ := json.Marshal(nodes)
			w.Write(data)
			return
		}
		var c Command
		if !decodeCommand(w, r, &c) {
			w.WriteHeader(400)
			return
		}
		if c.Action == "branch" {
			if c.Parent == "" || c.ForkAt == "" {
				w.WriteHeader(400)
				return
			}
			c.Action = "start"
		} else if c.ForkAt != "" {
			w.WriteHeader(400)
			return
		}
		if c.Action == "start" {
			w = launchResponse{w, &c}
		}
		mu.Lock()
		defer mu.Unlock()
		if c.Action == "start-rollout" || c.Action == "stop-rollout" {
			if err := h.planRollout(c, peers, time.Now().UTC()); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			close(changed)
			changed = make(chan struct{})
			w.WriteHeader(204)
			return
		}
		c.Batch = nil
		if h.pairs.revoked(c.Node) {
			w.WriteHeader(409)
			return
		}
		if c.Action == "organize" {
			if c.Label == nil || h.organize(c.Node, c.ID, *c.Label) != nil {
				http.Error(w, "Could not update session label", 409)
				return
			}
			close(changed)
			changed = make(chan struct{})
			w.WriteHeader(204)
			return
		}
		c.Label = nil
		p := peers[c.Node]
		if p == nil || time.Since(p.Seen) > 5*time.Second || len(p.queue) >= 64 {
			http.Error(w, "Client unavailable or busy", 409)
			return
		}
		if (c.Watch || c.Action == "watch") && !h.enabled {
			http.Error(w, "Exit notifications are not configured", 409)
			return
		}
		if c.needsIdleUpdater() && (p.HarnessUpdate != nil && p.HarnessUpdate.Running || p.Update != nil && (p.Update.Draining || p.Update.Pending) || slices.ContainsFunc(p.queue, func(q Command) bool { return q.Action == "update-client" && q.Operation != "check" })) {
			http.Error(w, "Client is updating. Wait for it to reconnect.", 409)
			return
		}
		switch c.Action {
		case "update-harness":
			if !slices.Contains(p.HarnessUpdaters, c.Tool) || !slices.Contains(p.Tools, c.Tool) || p.HarnessUpdate != nil && p.HarnessUpdate.Running || p.Update != nil && (p.Update.Draining || p.Update.Pending) || len(p.queue) > 0 || slices.ContainsFunc(p.Sessions, func(s *Session) bool { return s.Status == "running" }) {
				http.Error(w, "Client busy or update not enabled", 409)
				return
			}
			c = Command{Action: c.Action, Node: c.Node, Tool: c.Tool, ID: rand.Text()}
		case "update-client":
			if !p.Update.accepts(c.Operation) || slices.ContainsFunc(p.queue, func(q Command) bool { return q.Action == "update-client" }) {
				http.Error(w, "Update unavailable or already queued", 409)
				return
			}
			c = Command{Action: c.Action, Node: c.Node, ID: rand.Text(), Operation: c.Operation}
		case "capacity":
			if !p.Capacity.valid() || !c.Capacity.valid() || (c.Capacity.Warnings != nil && !p.CanWarnHost) || (!p.CanSetBudgets && (c.Capacity.HostUSD != 0 || c.Capacity.ProfileUSD != 0)) || (!p.CanScheduleMaintenance && (c.Capacity.Group != "" || c.Capacity.Maintenance != nil)) || (c.Capacity.PerProfile != 0 && !p.CanLimitProfiles) || slices.ContainsFunc(p.queue, func(cmd Command) bool { return cmd.Action == "capacity" }) {
				http.Error(w, "Invalid or pending capacity change", 409)
				return
			}
			c = Command{Action: c.Action, Node: c.Node, Capacity: c.Capacity, ID: rand.Text()}
		case "monitor", "acknowledge":
			if c.Action == "monitor" {
				if err := h.configureActivity(p, c, time.Now().UTC()); err != nil {
					http.Error(w, "Cannot configure monitoring", 409)
					return
				}
			} else {
				o := p.observations[c.ID]
				if o == nil || !o.quietSince.Equal(c.QuietSince) {
					http.Error(w, "Attention request expired", 409)
					return
				}
				o.acknowledged = true
			}
			close(changed)
			changed = make(chan struct{})
			w.WriteHeader(204)
			return
		case "supervise":
			if b == nil {
				w.WriteHeader(409)
				return
			}
			if err := b.supervise(p, c, peers); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			w.WriteHeader(204)
			return
		case "watch":
			if err := h.watch(c.Node, c.ID, c.Watch); err != nil {
				http.Error(w, "Unable to update alert", 409)
				return
			}
			close(changed)
			changed = make(chan struct{})
			w.WriteHeader(http.StatusNoContent)
			return
		case "chat-page", "claude-list", "session-files":
			files := c.Action == "session-files"
			if files && !p.CanCheckpoint && (strings.HasPrefix(c.Operation, "snapshot") || c.Operation == "restore-hunk") {
				w.WriteHeader(409)
				return
			}
			if files && (!p.CanInspectFiles || !slices.Contains([]string{"list", "read", "diff", "poll", "restore", "restore-hunk", "snapshot", "snapshot-file", "snapshot-status", "search", "media", "preview"}, c.Operation) || len(c.Input) > 4096 || len(c.BranchRef) > 255) {
				w.WriteHeader(400)
				return
			}
			if (c.Action == "chat-page" && !p.ChatHistory) || (c.Action == "claude-list" && (!p.ClaudeList || c.Profile != c.ID)) || !valid.MatchString(c.ID) || !valid.MatchString(c.RequestID) || !files && len(c.Input) > 9 {
				w.WriteHeader(400)
				return
			}
			if c.Operation == "poll" {
				for i, page := range p.pages {
					if page.Request == c.RequestID && page.ID == c.ID && time.Now().Before(page.Until) {
						p.pages = slices.Delete(p.pages, i, i+1)
						json.NewEncoder(w).Encode(page)
						return
					}
				}
				w.WriteHeader(204)
				return
			}
			if files {
				if (c.Operation == "restore" || c.Operation == "restore-hunk") && (!p.CanRestoreFiles || !valid.MatchString(c.Expected) || !valid.MatchString(c.Version)) {
					w.WriteHeader(400)
					return
				}
				c = Command{Action: c.Action, Node: c.Node, ID: c.ID, RequestID: c.RequestID, Input: c.Input, Operation: c.Operation, BranchRef: c.BranchRef, Version: c.Version, Expected: c.Expected, Hunk: c.Hunk}
			} else {
				c = Command{Action: c.Action, Node: c.Node, ID: c.ID, Profile: c.ID, RequestID: c.RequestID, Input: c.Input}
			}
		case "codex-captions":
			if !p.CanJoinCodex {
				w.WriteHeader(409)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(p.captions)
			return
		case "start":
			if c.hasMedia() && slices.ContainsFunc(p.queue, func(q Command) bool { return q.hasMedia() }) {
				http.Error(w, "An attachment is already awaiting delivery", 409)
				return
			}
			if c.Open == "join" && (c.WorkDir != "" || !p.CanJoinCodex || p.LoadedCodex.find(c.Profile, c.Conversation) == nil) {
				http.Error(w, "Conversation no longer loaded", 409)
				return
			}
			if !c.validOpen() || c.Open != "" && !p.CanOpenProvider {
				http.Error(w, "Unsupported conversation mode or invalid session identifier", 400)
				return
			}
			if c.BaseCommit != "" && !commitID.MatchString(c.BaseCommit) {
				w.WriteHeader(400)
				return
			}
			if (c.SourceTask != "" || c.BaseCommit != "") && (c.TaskID == "" || c.WorkDir == "" || !p.CanHandoff || p.GitMode != "worktree") {
				http.Error(w, "Commit handoff unavailable", 409)
				return
			}
			if c.Parent != "" {
				var ok bool
				for _, s := range p.Sessions {
					if s.ID == c.Parent {
						c, ok = s.followUp(c)
						break
					}
				}
				if !ok || slices.ContainsFunc(p.queue, func(q Command) bool { return q.Parent == c.Parent }) {
					http.Error(w, "Conversation unavailable or already continued", 409)
					return
				}
			}
			if c.ForkAt != "" && (!p.CanBranch || c.Tool == "Claude Code" && (p.Host == nil || !p.Host.Options[c.Tool].ForkSession)) {
				http.Error(w, "Provider branching unavailable on this client.", 409)
				return
			}
			if len(c.Attachments) > 0 && (!p.CanAttach || !c.validImage()) {
				http.Error(w, "Attachments unavailable for this client or provider", 409)
				return
			}
			if name, arg := slash(c.Input); c.Tool == "Codex" && c.OneShot != nil && name == "fork" && arg != "" && !p.CanForkTurn {
				http.Error(w, "Update this client to fork through a selected turn.", 409)
				return
			}
			if reason := c.commandError(p.CanChatCommands); reason != "" {
				http.Error(w, reason, http.StatusConflict)
				return
			}
			if c.hasMedia() && c.Tool == "Claude Code" && (p.Host == nil || !p.Host.Options[c.Tool].ImageStream) {
				http.Error(w, "Claude image input unavailable", 409)
				return
			}
			if r := c.OneShot; (c.Parent == "" || c.NextEffort != nil) && r != nil && r.Effort != "" {
				var options toolOptions
				var known bool
				if p.Host != nil {
					options, known = p.Host.Options[c.Tool]
				}
				if (known || r.Effort == "max" || r.Effort == "xhigh") && !slices.Contains(options.Efforts, r.Effort) {
					http.Error(w, "Reasoning effort unavailable on client", 400)
					return
				}
			}
			if c.OneShot != nil && (c.OneShot.ACP && (!p.HermesACP || c.TaskID != "") || c.OneShot.Native && (c.TaskID != "" || p.Host == nil || !p.Host.Options[c.Tool].AppServer) || !p.CanRunOnce || (c.OneShot.Review && !p.CanReview) || !c.OneShot.valid(c.Tool) || !p.supportsTask(c.Tool) || (c.TaskID == "" && !validInstruction(c.Input))) {
				http.Error(w, "Invalid or unsupported one-shot run", 400)
				return
			}
			if !workspaceAllowed(p.LaunchRoot, c.WorkDir) || (c.WorkDir != "" && !p.CanSetWorkDir) {
				http.Error(w, "Invalid or unsupported working directory", 400)
				return
			}
			if c.TimeoutMinutes < 0 || c.TimeoutMinutes > maxRunMinutes || (c.TimeoutMinutes > 0 && !p.CanTimeRuns) {
				http.Error(w, "Runtime limit unavailable or invalid", 409)
				return
			}
			if !c.Limits.validFor(p.LimitMode) {
				http.Error(w, "Resource limits unavailable or invalid", 409)
				return
			}
			if binaries[c.Tool] == "" || !valid.MatchString(c.Profile) {
				w.WriteHeader(400)
				return
			}
			if c.Tool == "Synaxis" && (p.Machine == nil || p.Machine.APIModels[c.Profile] == "" || (c.OneShot == nil && c.TaskID == "") || c.OneShot != nil && c.OneShot.Model != "" && c.OneShot.Model != p.Machine.APIModels[c.Profile]) {
				http.Error(w, "Choose a configured API profile and its default model", 400)
				return
			}
			if p.Capacity.spent(h.rows[c.Node], c.Tool, c.Profile) {
				http.Error(w, "Client or profile spending threshold reached", 409)
				return
			}
			if !p.canLaunch(c.Tool, c.Profile, nil) {
				http.Error(w, "No session slots available", 409)
				return
			}
			c.ID = fmt.Sprintf("%x", rand.Text()[:12])
			if c.OneShot == nil || c.TaskID != "" {
				c.Input = ""
			}
			if c.TaskID != "" {
				if c.WorkDir == "" && p.LaunchRoot != "" {
					c.WorkDir = p.LaunchRoot
				}
				if b == nil || !p.supportsTask(c.Tool) {
					http.Error(w, "Task or harness unavailable", 409)
					return
				}
				if c.RetryStage && (!p.CanReportIssues || c.Tool == "Hermes" && !p.HermesStream) {
					http.Error(w, "Rate-limit detection unavailable", 409)
					return
				}
				if err := b.reserve(&c); err != nil {
					if err == errBudget {
						http.Error(w, err.Error(), 409)
						return
					}
					http.Error(w, "Task or harness unavailable", 409)
					return
				}
			}
		case "permission":
			if !p.CanReview || !slices.ContainsFunc(p.Sessions, func(s *Session) bool {
				return s.ID == c.ID && s.Status == "running" && s.Permission != nil && s.Permission.accepts(c.Input) && s.Permission.ID == c.RequestID && time.Now().Before(s.Permission.Expires)
			}) || slices.ContainsFunc(p.queue, func(q Command) bool { return q.Action == "permission" && q.RequestID == c.RequestID }) {
				w.WriteHeader(409)
				return
			}
			c = Command{Node: c.Node, Action: c.Action, ID: c.ID, RequestID: c.RequestID, Input: c.Input}
		case "publish-stage":
			if b == nil || !p.CanHandoff || b.publishStage(c, p) != nil {
				http.Error(w, "Refresh the clean stage checkout before publishing.", 409)
				return
			}
			w.WriteHeader(204)
			return
		case "git":
			if !c.validGit(p.GitMode, p.LaunchRoot) || c.Operation == "clone-remote" && !slices.Contains(p.GitRemotes, c.NewName) {
				w.WriteHeader(400)
				return
			}
			git := Command{Node: c.Node, Action: c.Action, ID: c.ID, Operation: c.Operation, WorkDir: c.WorkDir, NewName: c.NewName, RequestID: c.RequestID}
			if c.Operation == "branch-worktree" {
				git.BaseCommit = c.BaseCommit
				git.BranchRef = c.BranchRef
			} else if c.Operation == "stage-worktree" {
				if b == nil || !p.CanHandoff {
					w.WriteHeader(409)
					return
				}
				git.BaseCommit = b.stageBase(c)
				if git.BaseCommit == "" {
					http.Error(w, "Stage or source commit unavailable", 409)
					return
				}
			} else if c.Parent != "" {
				if !p.CanHandoff || !slices.ContainsFunc(p.Sessions, func(s *Session) bool { return s.ID == c.Parent && s.WorkDir == c.WorkDir && s.Status == "exited" }) {
					w.WriteHeader(409)
					return
				}
				git.Parent = c.Parent
				if c.Operation == "stage-diff" {
					if b == nil {
						w.WriteHeader(409)
						return
					}
					git.BaseCommit = b.reviewBase(c)
					if git.BaseCommit == "" {
						w.WriteHeader(409)
						return
					}
				}
			}
			c = git
		case "browse":
			if !p.CanBrowse || len(c.WorkDir) > 4096 || !valid.MatchString(c.ID) {
				w.WriteHeader(400)
				return
			}
			c = Command{Node: c.Node, Action: c.Action, ID: c.ID, WorkDir: c.WorkDir}
		case "profile-login":
			if !p.CanProfileLogin {
				w.WriteHeader(409)
				return
			}
			switch c.Operation {
			case "begin":
				if !valid.MatchString(c.Profile) || !slices.Contains(p.Tools, c.Tool) || (c.Tool != "Claude Code" && c.Tool != "Codex" && c.Tool != "Hermes") || (p.login != nil && time.Now().Before(p.loginUntil) && (p.login.State == "starting" || p.login.State == "running")) || p.Check != nil && p.Check.State == "checking" {
					w.WriteHeader(409)
					return
				}
				c = Command{Node: c.Node, Action: c.Action, Operation: "begin", Tool: c.Tool, Profile: c.Profile, ID: rand.Text()}
			case "poll", "input", "cancel":
				if p.login == nil || c.ID != p.login.ID || time.Now().After(p.loginUntil) {
					w.WriteHeader(409)
					return
				}
				if c.Operation == "poll" {
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(p.login)
					return
				}
				if c.Operation == "input" && (len(c.Input) > 4096 || p.login.State != "running") {
					w.WriteHeader(409)
					return
				}
				c = Command{Node: c.Node, Action: c.Action, Operation: c.Operation, ID: c.ID, Input: c.Input}
			default:
				w.WriteHeader(400)
				return
			}
			if err := enqueue(p, c); err != nil {
				w.WriteHeader(503)
				return
			}
			if c.Operation == "begin" {
				p.login = &loginFrame{ID: c.ID, State: "starting"}
				p.loginUntil = time.Now().Add(11 * time.Minute)
				// Expire output even when the worker goes offline mid-flow.
				flowID := c.ID
				time.AfterFunc(11*time.Minute, func() {
					mu.Lock()
					defer mu.Unlock()
					if p.login != nil && p.login.ID == flowID {
						p.login = nil
					}
				})
			}
			if c.Operation == "cancel" {
				p.login = nil
			}
			w.Write([]byte(c.ID))
			return
		case "edit-profile":
			local := c.Operation == "local-default" || c.Operation == "local-reset"
			if !p.CanEditProfiles || !c.validProfileEdit() || !slices.Contains(p.Tools, c.Tool) ||
				local && (!p.LocalTerminal || !p.CanChooseLocalProfile) ||
				c.Operation == "purge" && (!p.CanPurge || p.Machine == nil || !slices.Contains(p.Machine.Archived[c.Tool], c.Profile)) ||
				c.Defaults != nil && (!p.CanSetDefaults || (c.Defaults.WatchSignIn || c.Defaults.StatusProvider != "") && !p.CanWatchSignIn) ||
				c.Defaults != nil && !c.Defaults.available(p.Machine, c.Tool) {
				w.WriteHeader(400)
				return
			}
			c = Command{Node: c.Node, Action: c.Action, ID: c.ID, Operation: c.Operation, ConfirmProfile: c.ConfirmProfile, Profile: c.Profile, Tool: c.Tool, NewName: c.NewName, Defaults: c.Defaults}
		case "check-profile":
			if !p.CanCheckProfile || (c.Tool != "Codex" && c.Tool != "Claude Code" && !(c.Tool == "Hermes" && (p.CanHermesUsage || p.CanWatchSignIn))) || !valid.MatchString(c.Profile) || p.Machine == nil || !slices.Contains(p.Machine.Profiles[c.Tool], c.Profile) || p.Check != nil && p.Check.State == "checking" {
				http.Error(w, "Profile unavailable or status check in progress", 409)
				return
			}
			c = Command{Action: c.Action, Node: c.Node, Tool: c.Tool, Profile: c.Profile}
		case "adjust":
			var target *Session
			for _, s := range p.Sessions {
				if s.ID == c.ID {
					target = s
					break
				}
			}
			if !p.CanAdjust || !c.Adjustment.allowed(target, p.LimitMode) {
				http.Error(w, "Invalid adjustment", 409)
				return
			}
		case "input", "stop", "graceful-stop":
			if c.Action == "graceful-stop" && !p.CanTimeRuns {
				w.WriteHeader(409)
				return
			}
			if !valid.MatchString(c.ID) {
				w.WriteHeader(400)
				return
			}
		default:
			w.WriteHeader(400)
			return
		}
		c.Supervisor = nil
		if err := enqueue(p, c); err != nil {
			p.taskRetry = true
			http.Error(w, "Unable to save command", 503)
			return
		}
		if c.Action == "start" {
			log.Printf("launch queued client=%q id=%q tool=%q profile=%q", c.Node, c.ID, c.Tool, c.Profile)
		}
		w.Write([]byte(c.ID))
	})
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	return &hubView{mux, accept, snapshot}
}

func serve(listen string) {
	sso, configErr := loadOwnerSSO()
	if configErr != nil {
		log.Fatal(configErr)
	}
	legacy := mustSetting("SYNAXIS_ADMIN")
	admin := legacy
	if admin == "" {
		admin = rand.Text() + rand.Text()
	}
	if len(admin) < 24 {
		log.Fatal("set SYNAXIS_ADMIN (24+ characters)")
	}
	keys := map[string]string{}
	used := map[string]bool{admin: true}
	var clients []string
	if configured := mustSetting("SYNAXIS_CLIENTS"); configured != "" {
		clients = strings.Split(configured, ",")
	}
	for _, entry := range clients {
		n, k, _ := strings.Cut(entry, "=")
		if !valid.MatchString(n) || len(k) < 24 || used[k] {
			log.Fatal("set SYNAXIS_CLIENTS=name=unique-key (24+ characters)")
		}
		keys[n] = k
		used[k] = true
	}
	if _, err := configuredHistoryLimit(); err != nil {
		log.Fatal(err)
	}
	token, user := mustSetting("SYNAXIS_PUSHOVER_TOKEN"), mustSetting("SYNAXIS_PUSHOVER_USER")
	if (token == "") != (user == "") {
		log.Fatal("set both SYNAXIS_PUSHOVER_TOKEN and SYNAXIS_PUSHOVER_USER")
	}
	sender, err := exitSender(token, user, mustSetting("SYNAXIS_EXIT_WEBHOOK"))
	if err != nil {
		log.Fatal(err)
	}
	sender, err = defaultText(mustSetting("SYNAXIS_TEXT_WEBHOOK"), sender)
	if err != nil {
		log.Fatal(err)
	}
	sender, err = defaultPush(mustSetting("SYNAXIS_WEB_PUSH_CONTACT"), sender)
	if err != nil {
		log.Fatal(err)
	}
	if err := sender.configure(mustSetting("SYNAXIS_BUDGET_WEBHOOK"), mustSetting("SYNAXIS_PRESSURE_WEBHOOK"), mustSetting("SYNAXIS_ALERT_PRIORITIES")); err != nil {
		log.Fatal(err)
	}
	mcpKeys := map[string]string{}
	if config := mustSetting("SYNAXIS_MCP_KEYS"); config != "" {
		for _, entry := range strings.Split(config, ",") {
			name, key, _ := strings.Cut(entry, "=")
			if keys[name] == "" || mcpKeys[name] != "" || len(key) < 24 || used[key] {
				log.Fatal("SYNAXIS_MCP_KEYS requires existing client names and separate unique keys (24+ characters)")
			}
			mcpKeys[name] = key
			used[key] = true
		}
	}
	hooks, err := parseHooks(mustSetting("SYNAXIS_WORKFLOW_HOOKS"), used, mcpKeys)
	if err != nil {
		log.Fatal(err)
	}
	var runBoard boardRun
	build := func(ctx context.Context, h *history, b *board) *http.ServeMux {
		if sender != nil {
			h.sender = sender
			h.enabled = true
			go h.dispatch(ctx, sender)
		}
		routes := http.NewServeMux()
		b.register(routes, admin)
		routes.HandleFunc(scanRoute, func(w http.ResponseWriter, r *http.Request) { b.scanProjects(w, r, keys) })
		routes.Handle("/", hubWithBoard(admin, keys, h, b))
		return routes
	}
	url, err := setting("SYNAXIS_DATABASE_URL")
	if err != nil {
		log.Fatal(err)
	}
	r := &replica{}
	if url != "" {
		cacheKey := mustSetting("SYNAXIS_CLUSTER_KEY")
		if cacheKey == "" {
			cacheKey = legacy
		} else if used[cacheKey] {
			log.Fatal("use a distinct cluster key")
		}
		if len(cacheKey) < 24 {
			log.Fatal("PostgreSQL replicas need the same SYNAXIS_CLUSTER_KEY (24+ characters)")
		}
		pool, err := openPool(context.Background(), url, admin, cacheKey, keys, mcpKeys, sender)
		if err != nil {
			log.Fatal("Cannot initialize shared control plane. Check database availability and schema version.")
		}
		r.db = pool.db
		runBoard = func(ctx context.Context, fn func(*board) error) error {
			return pool.run(ctx, "", true, false, func(u *unit) error { return fn(u.b) })
		}
		auth := newAccounts(r.db, "", legacy)
		if sender != nil {
			auth.push = sender.push
		}
		auth.sso = sso
		if err := auth.prepare(context.Background()); err != nil {
			log.Fatal(err)
		}
		r.handler = pool.pairs.routes(auth.routes(pool.routes(), admin), auth, admin)
	} else {
		dir := mustSetting("SYNAXIS_HISTORY_DIR")
		if dir == "" {
			config, err := os.UserConfigDir()
			if err != nil {
				log.Fatal(err)
			}
			dir = filepath.Join(config, "synaxis", "history")
		}
		if _, err := os.Lstat(filepath.Join(dir, ".incomplete")); !os.IsNotExist(err) {
			log.Fatal("Cannot open incomplete standalone state copy")
		}
		auth := newAccounts(nil, dir, legacy)
		auth.sso = sso
		if err := auth.prepare(context.Background()); err != nil {
			log.Fatal(err)
		}
		if sender != nil && sender.push != nil {
			auth.push = sender.push
			if err := auth.push.bind(context.Background(), nil, dir); err != nil {
				log.Fatal("Unable to initialize browser push storage")
			}
		}
		pairs, err := newPairs(nil, dir, keys)
		if err != nil {
			log.Fatal(err)
		}
		history, err := openHistory(dir, pairs.names(keys))
		if err != nil {
			log.Fatal(err)
		}

		history.pairs = pairs
		localBoard, err := openBoard(dir, mcpKeys)
		if err != nil {
			log.Fatal(err)
		}
		runBoard = func(_ context.Context, fn func(*board) error) error { return fn(localBoard) }
		r.handler = pairs.routes(auth.routes(build(context.Background(), history, localBoard), admin), auth, admin)
	}
	if sender != nil && url == "" {
		go dispatchBudgets(context.Background(), sender, runBoard)
	}
	r.handler = withHooks(r.handler, hooks, runBoard)
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		log.Fatal(err)
	}
	if service, err := advertiseDashboard(mustSetting("SYNAXIS_DISCOVERY_ORIGIN")); err != nil {
		log.Fatal("Unable to advertise the control plane. Check SYNAXIS_DISCOVERY_ORIGIN and multicast support.")
	} else if service != nil {
		log.Println("Local dashboard discovery enabled")
	}
	log.Println("Control plane listening on", listener.Addr())
	s := http.Server{Addr: listen, Handler: r, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(s.Serve(listener))
}

// Never allow a positional selector such as "latest" in place of a session ID.
var hermesID = regexp.MustCompile(`^(?:[0-9]{8}_[0-9]{6}_[a-zA-Z0-9_-]{4,64}|local-[0-9a-f]{64})$`)

func validThread(tool, id string) bool {
	return threadID.MatchString(id) || tool == "Hermes" && hermesID.MatchString(id)
}
