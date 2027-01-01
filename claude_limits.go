//go:build !controlplane

package main

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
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
	r.recordWindow(label, info.Reset, *info.Fraction*100)
}

func (r *usageReader) claudeUsageReport(data json.RawMessage) {
	var report struct {
		RateLimits struct {
			Limits []struct {
				Kind    string
				Percent *float64
				Reset   time.Time `json:"resets_at"`
				Scope   struct {
					Model struct {
						DisplayName string `json:"display_name"`
					}
				}
			}
		} `json:"rate_limits"`
	}
	if json.Unmarshal(data, &report) != nil {
		return
	}
	for _, row := range report.RateLimits.Limits {
		if row.Percent == nil || *row.Percent < 0 || *row.Percent > 100 {
			continue
		}
		label := ""
		switch row.Kind {
		case "session":
			label = "5h"
		case "weekly_all":
			label = "7d"
		case "weekly_scoped":
			model := strings.ToLower(row.Scope.Model.DisplayName)
			if strings.Contains(model, "opus") {
				label = "7d Opus"
			} else if strings.Contains(model, "sonnet") {
				label = "7d Sonnet"
			}
		}
		r.recordWindow(label, row.Reset.Unix(), *row.Percent)
	}
}

func (r *usageReader) recordWindow(label string, reset int64, percent float64) {
	now := time.Now().UTC()
	if label == "" || reset <= now.Unix() || reset > now.Add(8*24*time.Hour).Unix() {
		return
	}
	if r.limits == nil {
		r.limits = map[string]claudeLimit{}
	}
	r.limits[label] = claudeLimit{quotaWindow{Label: label, Used: int(math.Round(percent)), Reset: time.Unix(reset, 0).UTC()}, now}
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
