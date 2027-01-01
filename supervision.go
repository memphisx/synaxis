package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type reviewEvent struct {
	At             time.Time
	Status, Client string
}

// A one-shot authorization, bound to one source session and one destination
// harness. No terminal contents are part of the persisted watch or prompt.
type supervision struct {
	Backup      string `json:",omitempty"`
	BackupAfter int    `json:",omitempty"`

	OnProviderIssue                                    bool `json:",omitempty"`
	OnQuiet                                            bool `json:",omitempty"`
	OnPermission                                       bool `json:",omitempty"`
	TimeoutMinutes                                     int  `json:",omitempty"`
	Source, Session, Destination, Tool, Profile, Notes string
	FailuresOnly                                       bool
}

func (p *peer) slots() int {
	if p.HarnessUpdate != nil && p.HarnessUpdate.Running || p.Update != nil && (p.Update.Pending || p.Update.Draining) {
		return 0
	}
	available := 12
	if p.Capacity != nil {
		if p.Capacity.blockedAt(time.Now()) {
			return 0
		}
		available = p.Capacity.Limit
	}
	for _, s := range p.Sessions {
		if s.Status == "running" {
			available--
		}
	}
	for _, c := range p.queue {
		if c.Action == "capacity" {
			return 0
		}
		if c.Action == "start" {
			available--
		}
	}
	return available
}

func (p *peer) canLaunch(tool, profile string, staged []Command) bool {
	if p.slots() <= len(staged) {
		return false
	}
	if p.Capacity == nil || p.Capacity.PerProfile == 0 {
		return true
	}
	left := p.Capacity.PerProfile
	for _, s := range p.Sessions {
		if s.Status == "running" && s.Tool == tool && strings.EqualFold(s.Profile, profile) {
			left--
		}
	}
	for _, batch := range [][]Command{p.queue, staged} {
		for _, c := range batch {
			if c.Action == "start" && c.Tool == tool && strings.EqualFold(c.Profile, profile) {
				left--
			}
		}
	}
	return left > 0
}

// Thresholds gate admission on recent measurements. They do not reserve RAM.
func (s scheduledRun) resourcesReady(p *peer) bool {
	if s.MaxCPU == 0 && s.MinAvailableMiB == 0 {
		return true
	}
	h := p.Host
	if h == nil || h.Sampled.IsZero() {
		return false
	}
	age := p.Seen.Sub(h.Sampled)
	if age < -5*time.Second || age > 30*time.Second {
		return false
	}
	if s.MaxCPU > 0 && (h.CPU == nil || *h.CPU > float64(s.MaxCPU)) {
		return false
	}
	return s.MinAvailableMiB == 0 || h.Available>>20 >= uint64(s.MinAvailableMiB)
}

func (p *peer) supportsTask(tool string) bool {
	return p != nil && tool != "Shell" && binaries[tool] != "" && slices.Contains(p.TaskTools, tool) && slices.Contains(p.Tools, tool)
}

func (b *board) supervise(source *peer, c Command, peers map[string]*peer) error {
	b.Lock()
	defer b.Unlock()
	w := c.Supervisor
	if w == nil {
		return errors.New("missing supervisor")
	}
	w.Source = c.Node
	w.Session = c.ID
	dest := peers[w.Destination]
	if w.Source == w.Destination || b.destinations()[w.Destination] == "" || !dest.supportsTask(w.Tool) || time.Since(dest.Seen) > 5*time.Second || !valid.MatchString(w.Profile) || len(w.Notes) > 2048 || strings.ContainsRune(w.Notes, 0) {
		return errors.New("invalid supervisor or destination")
	}
	if w.Backup != "" {
		backup := peers[w.Backup]
		if w.Backup == w.Source || w.Backup == w.Destination || b.destinations()[w.Backup] == "" || !backup.supportsTask(w.Tool) || time.Since(backup.Seen) > 5*time.Second || w.BackupAfter < 1 || w.BackupAfter > 1440 || !backup.hasReviewProfile(w) || !dest.hasReviewProfile(w) {
			return errors.New("choose a separate online backup with the same tool and profile")
		}
	} else if w.BackupAfter != 0 {
		return errors.New("missing backup client")
	}
	if w.TimeoutMinutes < 0 || w.TimeoutMinutes > maxRunMinutes || w.TimeoutMinutes > 0 && !dest.CanTimeRuns {
		return errors.New("unsupported supervisor time limit")
	}
	if !slices.ContainsFunc(source.Sessions, func(s *Session) bool { return s.ID == w.Session && s.Status == "running" }) {
		return errors.New("source session is not running")
	}
	for _, t := range b.tasks {
		if t.Supervisor != nil && t.To == w.Source && t.SessionID != "" && t.SessionID == w.Session {
			return errors.New("a supervisor cannot itself be supervised")
		}
		if t.Supervisor != nil && t.Supervisor.Source == w.Source && t.Supervisor.Session == w.Session && t.Status != "cancelled" {
			return errors.New("session already supervised")
		}
	}
	now := time.Now().UTC()
	t := task{ID: rand.Text(), To: w.Destination, Status: "watching", Supervisor: w, Created: now, Updated: now, Description: w.Notes}
	return b.insert(t)
}

func (p *peer) hasReviewProfile(w *supervision) bool {
	return p != nil && p.Machine != nil && slices.Contains(p.Machine.Profiles[w.Tool], w.Profile) && (w.TimeoutMinutes == 0 || p.CanTimeRuns)
}

func supervisionOutcome(sessions []*Session, id string) string {
	for _, s := range sessions {
		if s.ID != id {
			continue
		}
		switch s.Status {
		case "running", "exited", "failed", "stopped", "timed out", "memory threshold exceeded", "CPU threshold exceeded", "resource sampling unavailable":
			return s.Status
		default:
			return "ended abnormally"
		}
	}
	return "interrupted"
}

// The first eligible report wins the board transaction. Retries stay with the
// client that received the initial prompt and may already have changed files.
func (t task) scheduledFor(name string) bool {
	if w := t.Supervisor; w != nil && len(t.Previous) == 0 && w.Backup != "" && w.Backup == name && t.SessionID == "" {
		return true
	}
	if t.Schedule == nil || len(t.Schedule.Candidates) == 0 || len(t.Previous) > 0 {
		return t.To == name
	}
	return slices.Contains(t.Schedule.Candidates, name)
}

// Called with the hub lock on each authenticated report. Only the source can
// trigger a watch, and only a fresh destination report can consume it.
func (b *board) advance(name string, p *peer, history []record) ([]Command, error) {
	b.Lock()
	defer b.Unlock()
	var rows []task
	var launches []Command
	// Order only eligible rows. Keep persisted board order unchanged.
	var order []int
	for i, t := range b.tasks {
		if (t.Status == "waiting" && t.scheduledFor(name) && (t.Schedule == nil || !p.Seen.Before(t.Schedule.At))) || (t.Status == "watching" && t.Supervisor != nil && t.Supervisor.Source == name) {
			order = append(order, i)
		}
	}
	priority := func(t task) int {
		if t.Schedule != nil {
			return t.Schedule.Priority
		}
		return 0
	}
	slices.SortStableFunc(order, func(i, j int) int {
		x, y := b.tasks[i], b.tasks[j]
		if d := priority(y) - priority(x); d != 0 {
			return d
		}
		due := func(t task) time.Time {
			if t.Schedule != nil {
				return t.Schedule.At
			}
			return t.Updated
		}
		return due(x).Compare(due(y))
	})
	for _, i := range order {
		t := b.tasks[i]
		w := t.Supervisor
		schedule := t.Schedule
		if w == nil && schedule == nil && t.StageRetry == nil {
			continue
		}
		switch {
		case t.StageRetry != nil && t.Workflow != nil && t.Status == "waiting":
			if t.held() || p.Seen.Before(t.RetryAfter) {
				continue
			}
			if t.RetryAfter.IsZero() || !p.Seen.Before(t.RetryAfter.Add(10*time.Minute)) {
				t.StageRetry = nil
				t.RetryAfter = time.Time{}
				t.Status = "failed"
				break
			}
			cmd, ok := b.stageRetryCommand(t, p, history, launches)
			if !ok {
				continue
			}
			t.Previous = []previousAttempt{{SessionID: t.SessionID, Status: "failed", RunDir: t.RunDir, Reopened: p.Seen}}
			t.Decisions = append(slices.Clone(t.Decisions), decision{Action: "retry-rate-limit", At: p.Seen})
			t.StageRetry = nil
			t.RetryAfter = time.Time{}
			t.Status = "dispatched"
			t.SessionID = cmd.ID
			launches = append(launches, cmd)
		case w != nil && t.Status == "watching" && w.Source == name:
			outcome := supervisionOutcome(p.Sessions, w.Session)
			if outcome == "running" {
				outcome = w.attention(p, history)
				if outcome == "" {
					continue
				}
			} else if w.OnProviderIssue {
				for _, s := range p.Sessions {
					if s.ID == w.Session && knownIssue(s.ProviderIssue) {
						outcome += " with provider diagnostic: " + s.ProviderIssue
					}
				}
			}
			t.Trigger = outcome
			t.Status = "waiting"
			if w.FailuresOnly && outcome == "exited" {
				t.Status = "skipped"
			}
			t.Description = fmt.Sprintf("Review session %s on client %s. Observed outcome: %s. Summarize the outcome, distinguish unknowns, and recommend follow-up steps. Do not modify files or run corrective actions. No terminal transcript is available.", w.Session, w.Source, outcome)
			if w.Notes != "" {
				t.Description += "\nOperator context: " + w.Notes
			}
		case t.Status == "waiting" && t.scheduledFor(name):
			var tool, profile string
			var timeout int
			if schedule != nil {
				if schedule.MaxDelayMinutes > 0 && p.Seen.After(schedule.At.Add(time.Duration(schedule.MaxDelayMinutes)*time.Minute)) {
					t.Status = "skipped"
					break
				}
				if len(schedule.Candidates) > 0 && (p.Machine == nil || !slices.Contains(p.Machine.Profiles[schedule.Tool], schedule.Profile)) {
					continue
				}
				if p.Seen.Before(t.RetryAfter) || (schedule.RetryRateLimit && (!p.CanReportIssues || !p.CanRunOnce || schedule.Tool == "Hermes" && !p.HermesStream)) || !schedule.resourcesReady(p) {
					continue
				}
				tool, profile, timeout = schedule.Tool, schedule.Profile, schedule.TimeoutMinutes
			} else {
				if w.Backup != "" {
					// After the grace period either eligible machine may win the same
					// transactional dispatch. Never move a review that was already sent.
					if !p.hasReviewProfile(w) || len(t.Previous) == 0 && name == w.Backup && p.Seen.Before(t.Updated.Add(time.Duration(w.BackupAfter)*time.Minute)) {
						continue
					}
				}
				tool, profile, timeout = w.Tool, w.Profile, w.TimeoutMinutes
			}
			if (timeout > 0 && !p.CanTimeRuns) || b.destinations()[name] == "" || !p.supportsTask(tool) || len(p.queue)+len(launches) >= 64 || !p.canLaunch(tool, profile, launches) || p.Capacity.spent(history, tool, profile) {
				continue
			}
			input := t.Description
			var structured *runOptions
			if schedule != nil && schedule.RetryRateLimit {
				structured = &runOptions{}
			}
			if schedule != nil && schedule.ReportWorkflow != "" {
				prompt := reportPrompt(b.tasks, schedule.ReportWorkflow, t.Description, p.Seen)
				if !validInstruction(prompt) {
					t.Status = "skipped"
					break
				}
				input = prompt
			}
			t.To = name
			t.Status = "dispatched"
			t.RetryAfter = time.Time{}
			t.SessionID = rand.Text()
			launches = append(launches, Command{Action: "start", Node: name, Tool: tool, Profile: profile, TimeoutMinutes: timeout, TaskID: t.ID, ID: t.SessionID, Input: input, OneShot: structured})
		default:
			continue
		}
		if rows == nil {
			rows = slices.Clone(b.tasks)
		}
		t.Updated = time.Now().UTC()
		rows[i] = t
	}
	if rows != nil {
		if err := b.commit(rows); err != nil {
			return nil, err
		}
	}
	return launches, nil
}

// Only normalized events cross into the review prompt. The supervisor cannot
// answer a permission request or consume the operator's quiet alert.
func (w *supervision) attention(p *peer, rows []record) string {
	if w.OnProviderIssue {
		for _, s := range p.Sessions {
			if s.ID == w.Session && knownIssue(s.ProviderIssue) {
				return "provider diagnostic: " + s.ProviderIssue
			}
		}
	}
	if w.OnPermission {
		for _, session := range p.Sessions {
			if session.ID == w.Session && session.Permission != nil && session.Permission.Expires.After(p.Seen) {
				return "running with a tool permission request awaiting operator review"
			}
		}
	}
	if o := p.observations[w.Session]; w.OnQuiet && o != nil && !p.HistoryError {
		for _, r := range rows {
			if r.ID == w.Session && r.Activity != nil && o.needsAttention(r.Activity.IdleSeconds) {
				if inputHint(p.Sessions, w.Session) {
					return "quiet with a possible interactive confirmation prompt awaiting operator review"
				}
				return fmt.Sprintf("running with no terminal output for at least %d seconds", r.Activity.IdleSeconds)
			}
		}
	}
	return ""
}

func knownIssue(code string) bool {
	switch code {
	case "rate", "auth", "quota", "context", "repeated", "budget", "network", "model", "overloaded":
		return true
	}
	return false
}

// Generate a fresh bounded status report at dispatch without forwarding
// instructions, results, repository names, account names or terminal content.
func reportPrompt(tasks []task, workflow, notes string, now time.Time) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Write a short workflow digest as of %s. Summarize progress, changes in the last 24 hours, decisions, blockers and next steps. Distinguish unknowns. Use only the status snapshot below. Do not run tools or modify anything.\nOperator context: %s\n", now.UTC().Format(time.RFC3339), notes)
	count := 0
	for _, t := range tasks {
		f := t.Workflow
		if f == nil || f.ID != workflow {
			continue
		}
		count++
		if !valid.MatchString(t.To) || !valid.MatchString(t.Status) {
			return ""
		}
		fmt.Fprintf(&out, "Task %d stage %d client %s status %s updated %s", count, f.Number, t.To, t.Status, t.Updated.UTC().Format(time.RFC3339))
		if f.Paused {
			out.WriteString(" paused")
		}
		if t.Handoff != nil && commitID.MatchString(t.Handoff.Head) {
			fmt.Fprintf(&out, " commit %.12s", t.Handoff.Head)
		}
		if n := len(t.Decisions); n > 0 {
			d := t.Decisions[n-1]
			if valid.MatchString(d.Action) {
				fmt.Fprintf(&out, " last decision %s at %s", d.Action, d.At.UTC().Format(time.RFC3339))
			}
		}
		out.WriteByte('\n')
	}
	if count == 0 {
		return ""
	}
	return out.String()
}

// The hub holds the client's history lock or the corresponding SQL transaction.
// Use the same cost precedence as the project gate.
func (l *launchPolicy) spent(rows []record, tool, profile string) bool {
	if l == nil || (l.HostUSD == 0 && l.ProfileUSD == 0) {
		return false
	}
	var all, matching float64
	for _, r := range rows {
		if r.Usage == nil {
			continue
		}
		price := r.Usage.USD
		if price == nil {
			price = r.Usage.EstimatedUSD
		}
		if price == nil || *price < 0 {
			continue
		}
		all += *price
		if r.Tool == tool && strings.EqualFold(r.Profile, profile) {
			matching += *price
		}
	}
	return l.HostUSD > 0 && all >= l.HostUSD*(1-1e-12) || l.ProfileUSD > 0 && matching >= l.ProfileUSD*(1-1e-12)
}

// Retries are bound to the authorized client, profile, directory and options.
// Never retry a lost acknowledgement, missing session, or ambiguous failure.
func (b *board) stageRetryCommand(t task, p *peer, history []record, staged []Command) (Command, bool) {
	r := t.StageRetry
	if len(t.Previous) != 0 || t.BaseCommit != "" || b.destinations()[t.To] == "" || b.budgetReached(t) || p.Capacity.spent(history, r.Tool, r.Profile) ||
		!p.CanReportIssues || !p.CanRunOnce || !p.supportsTask(r.Tool) || r.Tool == "Hermes" && !p.HermesStream || r.Options.Review && !p.CanReview ||
		r.TimeoutMinutes > 0 && !p.CanTimeRuns || !r.Limits.validFor(p.LimitMode) || !workspaceAllowed(p.LaunchRoot, t.RunDir) || t.RunDir != "" && !p.CanSetWorkDir ||
		r.Watch && (b.history == nil || !b.history.enabled) || p.Machine == nil || !slices.Contains(p.Machine.Profiles[r.Tool], r.Profile) ||
		len(p.queue)+len(staged) >= 64 || !p.canLaunch(r.Tool, r.Profile, staged) {
		return Command{}, false
	}
	opts := r.Options
	return Command{Action: "start", Node: t.To, TaskID: t.ID, ID: rand.Text(), Input: t.Description, Tool: r.Tool, Profile: r.Profile, TimeoutMinutes: r.TimeoutMinutes, OneShot: &opts, WorkDir: t.RunDir, Limits: r.Limits, Watch: r.Watch}, true
}
