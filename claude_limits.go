//go:build !controlplane

package main

import (
	"encoding/json"
	"math"
	"slices"
	"time"
)

type claudeLimit struct {
	quotaWindow
	observed time.Time
}

// Retain only known time windows, never provider account fields.
func (r *usageReader) claudeLimit(data json.RawMessage) {
	var info struct {
		Window   string   `json:"rateLimitType"`
		Reset    int64    `json:"resetsAt"`
		Fraction *float64 `json:"utilization"`
	}
	if json.Unmarshal(data, &info) != nil || info.Fraction == nil || *info.Fraction < 0 || *info.Fraction > 1 {
		return
	}
	label := map[string]string{"five_hour": "5h", "seven_day": "7d", "seven_day_opus": "7d Opus", "seven_day_sonnet": "7d Sonnet"}[info.Window]
	now := time.Now().UTC()
	if label == "" || info.Reset <= now.Unix() || info.Reset > now.Add(8*24*time.Hour).Unix() {
		return
	}
	if r.limits == nil {
		r.limits = map[string]claudeLimit{}
	}
	r.limits[label] = claudeLimit{quotaWindow{Label: label, Used: int(math.Round(*info.Fraction * 100)), Reset: time.Unix(info.Reset, 0).UTC()}, now}
}

// Called with the agent lock held. Compare observations across concurrent sessions.
func (a *agent) claudeWindows(profile string, now time.Time) []quotaWindow {
	latest := map[string]claudeLimit{}
	for _, job := range a.jobs {
		if job.Tool != "Claude Code" || job.Profile != profile {
			continue
		}
		for label, l := range job.limits {
			if l.observed.After(latest[label].observed) {
				latest[label] = l
			}
		}
	}
	var out []quotaWindow
	for _, l := range latest {
		if l.Reset.After(now) {
			q := l.quotaWindow
			q.Observed = l.observed
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b quotaWindow) int { return a.Reset.Compare(b.Reset) })
	return out
}
