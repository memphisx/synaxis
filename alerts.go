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
	token, user, endpoint string
	client                *http.Client
}

func newPushover(token, user string) *alertSender {
	return &alertSender{token, user, "https://api.pushover.net/1/messages.json", &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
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
	form := url.Values{"token": {p.token}, "user": {p.user}, "title": {"Synaxis"}, "message": {msg}}
	body, content := form.Encode(), "application/x-www-form-urlencoded"
	if p.token == "" {
		data, err := json.Marshal(map[string]string{"event": "session.exit", "client": name, "session": r.ID, "tool": tool, "outcome": outcome})
		if err != nil {
			return false, false
		}
		body, content = string(data), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", p.endpoint, strings.NewReader(body))
	if err != nil {
		return false, false
	}
	req.Header.Set("Content-Type", content)
	res, err := p.client.Do(req)
	if err != nil {
		return false, true
	}
	defer res.Body.Close()
	if p.token == "" {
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
