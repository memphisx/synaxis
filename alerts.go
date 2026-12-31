package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Only record finalized attempts. Provider responses may include private details.
type alertAttempt struct {
	Number  int
	At      time.Time
	Outcome string
}

type alertSender struct {
	plainText             bool
	push                  *browserPush
	routes                map[string]string
	priority              map[string]string
	token, user, endpoint string
	client                *http.Client
}

func newPushover(token, user string) *alertSender {
	return &alertSender{token: token, user: user, endpoint: "https://api.pushover.net/1/messages.json", client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func defaultText(endpoint string, existing *alertSender) (*alertSender, error) {
	if endpoint == "" {
		return existing, nil
	}
	sender, err := exitSender("", "", endpoint)
	if existing != nil || err != nil {
		return nil, fmt.Errorf("SYNAXIS_TEXT_WEBHOOK requires HTTPS and a single default notification channel")
	}
	sender.plainText = true
	return sender, nil
}

func exitSender(token, user, hook string) (*alertSender, error) {
	if hook == "" {
		if token == "" {
			return nil, nil
		}
		return newPushover(token, user), nil
	}
	u, err := url.Parse(hook)
	if token != "" || user != "" || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("configure one exit channel using Pushover or a valid HTTPS SYNAXIS_EXIT_WEBHOOK without user info or fragment")
	}
	p := newPushover("", "")
	p.endpoint = hook
	return p, nil
}

// Keep exit delivery as the default for existing installations. Overrides
// select one destination per event so retries cannot duplicate a second send.
func (p *alertSender) configure(budget, pressure, priorities string) error {
	if p == nil {
		if budget != "" || pressure != "" || priorities != "" {
			return fmt.Errorf("notification overrides require a default exit channel")
		}
		return nil
	}
	routes := map[string]string{}
	for kind, endpoint := range map[string]string{"project.budget": budget, "host.pressure": pressure} {
		if endpoint == "" {
			continue
		}
		if _, err := exitSender("", "", endpoint); err != nil {
			return fmt.Errorf("invalid HTTPS webhook for %s", kind)
		}
		routes[kind] = endpoint
	}
	levels := map[string]string{}
	if priorities != "" {
		for _, entry := range strings.Split(priorities, ",") {
			kind, level, _ := strings.Cut(strings.TrimSpace(entry), "=")
			if !slices.Contains([]string{"session.exit", "project.budget", "host.pressure"}, kind) || levels[kind] != "" || !slices.Contains([]string{"low", "normal", "high"}, level) {
				return fmt.Errorf("expected unique event=low, event=normal or event=high entries in SYNAXIS_ALERT_PRIORITIES")
			}
			levels[kind] = level
		}
	}
	p.routes, p.priority = routes, levels
	return nil
}

// Use a fixed set of labels so the provider never receives arbitrary terminal
// text, process errors, profile names, or user input.
func (p *alertSender) send(ctx context.Context, name string, r record) (accepted, retry bool) {
	tool := r.Tool
	if binaries[tool] == "" {
		tool = "Session"
	}
	outcome := "stopped with an error"
	switch r.Status {
	case "memory threshold exceeded", "CPU threshold exceeded":
		outcome = "stopped (" + r.Status + ")"
	case "exited", "stopped", "timed out":
		outcome = r.Status
	case "interrupted":
		outcome = "was interrupted"
	case "failed":
		outcome = "failed to start"
	}
	msg := fmt.Sprintf("%s %s on %s %s.", tool, r.ID[max(0, len(r.ID)-8):], name, outcome)
	return p.post(ctx, msg, map[string]string{"event": "session.exit", "client": name, "session": r.ID, "tool": tool, "outcome": outcome})
}

func (p *alertSender) post(ctx context.Context, msg string, event map[string]string) (accepted, retry bool) {
	kind := event["event"]
	endpoint := p.endpoint
	hook := p.token == ""
	if target := p.routes[kind]; target != "" {
		endpoint = target
		hook = true
	}
	level := p.priority[kind]
	if p.push != nil && p.routes[kind] == "" {
		return p.push.send(ctx, kind, level)
	}
	form := url.Values{"token": {p.token}, "user": {p.user}, "title": {"Synaxis"}, "message": {msg}}
	if level != "" {
		if hook {
			event["priority"] = level
		} else {
			form.Set("priority", map[string]string{"low": "-1", "normal": "0", "high": "1"}[level])
		}
	}
	body, content := "", "application/x-www-form-urlencoded"
	if p.plainText && p.routes[kind] == "" {
		content = "text/plain; charset=utf-8"
		switch kind {
		case "session.exit":
			body = "Synaxis · A watched session ended. Open History for details."
		case "project.budget":
			body = "Synaxis · A project reached its spending threshold. Open Projects for details."
		case "host.pressure":
			body = "Synaxis · A machine reported high resource usage. Open Clients for details."
		default:
			return false, false
		}
		if level != "" {
			body = "[" + level + "] " + body
		}
	} else if hook {
		data, err := json.Marshal(event)
		if err != nil {
			return false, false
		}
		body, content = string(data), "application/json"
	} else {
		body = form.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(body))
	if err != nil {
		return false, false
	}
	req.Header.Set("Content-Type", content)
	res, err := p.client.Do(req)
	if err != nil {
		return false, true
	}
	defer res.Body.Close()
	if hook {
		return res.StatusCode >= 200 && res.StatusCode < 300, res.StatusCode == 429 || res.StatusCode >= 500
	}
	if res.StatusCode != 200 {
		return false, res.StatusCode >= 500
	}
	var reply struct{ Status int }
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&reply) != nil {
		return false, true
	}
	return reply.Status == 1, false
}

func (h *history) watch(name, id string, enable bool) error {
	rows := slices.Clone(h.rows[name])
	for i, r := range rows {
		if r.ID != id || r.Status != "running" {
			continue
		}
		rows[i].Alert = ""
		if enable {
			rows[i].Alert = "watching"
		}
		if err := h.save(name, rows); err != nil {
			return err
		}
		h.rows[name] = rows
		return nil
	}
	return fmt.Errorf("session is no longer running")
}

// A single dispatcher drains persisted alerts. Only state transitions hold
// the hub lock. The provider call runs outside it.
func (h *history) dispatch(ctx context.Context, p *alertSender) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.deliverOne(ctx, p, now.UTC())
		}
	}
}

func (h *history) deliverOne(ctx context.Context, p *alertSender, now time.Time) {
	h.mu.Lock()
	var name string
	var next record
	for client, rows := range h.rows {
		for _, r := range rows {
			if r.Alert == "pending" && (r.RetryAt == nil || !r.RetryAt.After(now)) && (name == "" || r.FirstSeen.Before(next.FirstSeen)) {
				name, next = client, r
			}
		}
	}
	h.mu.Unlock()
	if name == "" {
		return
	}
	ok, retry := p.send(ctx, name, next)
	if ctx.Err() != nil {
		return
	}
	h.finishAlert(name, next, ok, retry)
}
func (h *history) finishAlert(name string, next record, ok, retry bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, r := range h.rows[name] {
		if r.ID != next.ID || r.Alert != "pending" {
			continue
		}
		now := time.Now().UTC()
		r.Attempts++
		r.RetryAt = nil
		switch {
		case ok:
			r.Alert = "sent"
		case retry && r.Attempts < 3:
			at := now.Add(time.Duration(r.Attempts) * 10 * time.Second)
			r.RetryAt = &at
		default:
			r.Alert = "failed"
			log.Printf("Exit notification failed for %s session %s", name, r.ID)
		}
		var entries []alertAttempt
		if r.AlertLog != nil {
			entries = slices.Clone(*r.AlertLog)
		}
		outcome := r.Alert
		if outcome == "pending" {
			outcome = "retry"
		}
		entries = append(entries, alertAttempt{Number: r.Attempts, At: now, Outcome: outcome})
		r.AlertLog = &entries
		h.rows[name][i] = r
		if err := h.save(name, h.rows[name]); err != nil {
			log.Printf("saving alert status for %s: %v", name, err)
		}
		return
	}
}

// Delivery checkpoints are stored with their project, independently of its
// editable revision. A lease allows takeover after a crashed dispatcher.
type budgetAlert struct {
	Level, Attempts int
	Status          string
	Next            time.Time
}

func dispatchBudgets(ctx context.Context, sender *alertSender, run boardRun) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := deliverBudget(ctx, sender, run, time.Now().UTC()); err != nil && ctx.Err() == nil {
				log.Print("Could not persist project budget notification")
			}
		}
	}
}

func deliverBudget(ctx context.Context, sender *alertSender, run boardRun, now time.Time) error {
	var id string
	var claim budgetAlert
	err := run(ctx, func(b *board) error {
		// PostgreSQL may retry this callback after a concurrent claim.
		id = ""
		b.history.mu.Lock()
		defer b.history.mu.Unlock()
		b.Lock()
		defer b.Unlock()
		for i, p := range b.projects {
			if !p.NotifyBudget || p.Archived || p.BudgetUSD <= 0 {
				continue
			}
			a := p.BudgetAlert
			if a != nil && (a.Next.After(now) || (a.Level == 100 && a.Status != "pending")) {
				continue
			}
			total := b.projectCost(p.ID)
			level := 0
			if total >= p.BudgetUSD*(1-1e-12) {
				level = 100
			} else if total >= p.BudgetUSD*0.8*(1-1e-12) {
				level = 80
			}
			switch {
			case level > 0 && (a == nil || level > a.Level):
				claim = budgetAlert{Level: level, Status: "pending"}
			case a != nil && a.Status == "pending":
				claim = *a
			default:
				continue
			}
			claim.Next = now.Add(30 * time.Second)
			id = p.ID
			rows := slices.Clone(b.projects)
			rows[i].BudgetAlert = &claim
			return b.commitProjects(rows)
		}
		return nil
	})
	if err != nil || id == "" {
		return err
	}
	ref := id[max(0, len(id)-8):]
	msg := fmt.Sprintf("Project %s reached %d%% of its spending target.", ref, claim.Level)
	ok, retry := sender.post(ctx, msg, map[string]string{"event": "project.budget", "project": ref, "threshold": fmt.Sprint(claim.Level)})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return run(ctx, func(b *board) error {
		b.Lock()
		defer b.Unlock()
		for i, p := range b.projects {
			if p.ID != id || p.BudgetAlert == nil || *p.BudgetAlert != claim {
				continue
			}
			a := claim
			a.Attempts++
			a.Next = time.Time{}
			switch {
			case ok:
				a.Status = "sent"
			case retry && a.Attempts < 3:
				a.Next = time.Now().UTC().Add(time.Duration(a.Attempts) * 10 * time.Second)
			default:
				a.Status = "failed"
			}
			rows := slices.Clone(b.projects)
			rows[i].BudgetAlert = &a
			return b.commitProjects(rows)
		}
		return nil
	})
}
