package main

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

type activitySettings struct {
	BusyCPU        int `json:",omitempty"`
	IdleSeconds    int
	SummarySeconds int
}

type activitySummary struct {
	Start, End time.Time
	Bytes      int64
	PeakCPU    float64
	PeakRSS    int
}

// Stored with the history record. Treat observations as immutable because
// WebSocket writers may still be encoding a previous snapshot.
type activity struct {
	activitySettings
	Summaries []activitySummary
}

// Partial samples and attention requests are valid only for a continuous
// reporting interval. The output cursor includes bytes lost to buffer rollover.
type observation struct {
	last, quietSince time.Time
	offset           int64
	acknowledged     bool
	partial          activitySummary
}

type activityView struct {
	PossibleInput bool `json:",omitempty"`
	activitySettings
	Latest     *activitySummary
	Attention  bool
	QuietSince time.Time
}

func (o *observation) view(a *activity) activityView {
	v := activityView{activitySettings: a.activitySettings, Attention: o.needsAttention(a.IdleSeconds), QuietSince: o.quietSince}
	if len(a.Summaries) > 0 {
		v.Latest = &a.Summaries[0]
	}
	return v
}

func (s activitySettings) valid() bool {
	if s.BusyCPU < 0 || s.BusyCPU > 100 || s.BusyCPU > 0 && s.IdleSeconds == 0 {
		return false
	}
	for _, seconds := range []int{s.IdleSeconds, s.SummarySeconds} {
		if seconds != 0 && (seconds < 10 || seconds > 86400) {
			return false
		}
	}
	return true
}

func (o *observation) sample(s *Session, cfg activitySettings, now time.Time) *activitySummary {
	end := s.Offset + int64(len(s.Output))
	if o.last.IsZero() || now.Sub(o.last) >= 5*time.Second || now.Before(o.last) || end < o.offset {
		*o = observation{offset: end, quietSince: now, partial: activitySummary{Start: now}}
	}
	if end != o.offset || cfg.BusyCPU > 0 && s.CPU >= float64(cfg.BusyCPU) {
		o.quietSince = now
		o.acknowledged = false
	}
	o.partial.Bytes += end - o.offset
	o.partial.PeakCPU = max(o.partial.PeakCPU, s.CPU)
	o.partial.PeakRSS = max(o.partial.PeakRSS, s.RSS)
	o.offset = end
	o.last = now
	if cfg.SummarySeconds == 0 || now.Sub(o.partial.Start) < time.Duration(cfg.SummarySeconds)*time.Second {
		return nil
	}
	result := o.partial
	result.End = now
	o.partial = activitySummary{Start: now}
	return &result
}

func (o *observation) needsAttention(seconds int) bool {
	return seconds > 0 && !o.acknowledged && o.last.Sub(o.quietSince) >= time.Duration(seconds)*time.Second
}

func (h *history) configureActivity(p *peer, c Command, now time.Time) error {
	if !c.Activity.valid() {
		return errors.New("invalid monitoring interval")
	}
	for _, s := range p.Sessions {
		if s.ID != c.ID || s.Status != "running" {
			continue
		}
		rows := slices.Clone(h.rows[p.Name])
		for i, r := range rows {
			if r.ID != s.ID || r.Status != "running" {
				continue
			}
			a := &activity{activitySettings: c.Activity}
			if r.Activity != nil {
				a.Summaries = r.Activity.Summaries
			}
			rows[i].Activity = a
			if err := h.save(p.Name, rows); err != nil {
				return err
			}
			h.rows[p.Name] = rows
			if p.observations == nil {
				p.observations = make(map[string]*observation)
			}
			o := &observation{}
			o.sample(s, c.Activity, now)
			p.observations[s.ID] = o
			return nil
		}
	}
	return errors.New("running session not found")
}

func (h *history) sampleActivity(p *peer, now time.Time) error {
	if p.observations == nil {
		p.observations = make(map[string]*observation)
	}
	var rows []record
	for id := range p.observations {
		if !slices.ContainsFunc(p.Sessions, func(s *Session) bool { return s.ID == id && s.Status == "running" }) {
			delete(p.observations, id)
		}
	}
	for i, r := range h.rows[p.Name] {
		if r.Activity == nil || r.Status != "running" || r.Activity.activitySettings == (activitySettings{}) {
			continue
		}
		for _, s := range p.Sessions {
			if s.ID != r.ID || s.Status != "running" {
				continue
			}
			o := p.observations[s.ID]
			if o == nil {
				o = &observation{}
				p.observations[s.ID] = o
			}
			if summary := o.sample(s, r.Activity.activitySettings, now); summary != nil {
				if rows == nil {
					rows = slices.Clone(h.rows[p.Name])
				}
				a := *r.Activity
				a.Summaries = append([]activitySummary{*summary}, a.Summaries...)
				a.Summaries = a.Summaries[:min(len(a.Summaries), 12)]
				rows[i].Activity = &a
			}
		}
	}
	if rows == nil {
		return nil
	}
	if err := h.save(p.Name, rows); err != nil {
		return err
	}
	h.rows[p.Name] = rows
	return nil
}

// Only classify the last visible line after the configured quiet interval.
// A hint is never permission to type or to change the lifecycle of a process.
var terminalStyle = regexp.MustCompile("\\x1b\\[[0-?]*[ -/]*[@-~]")
var promptEnding = regexp.MustCompile(`(?i)(?:\[(?:y/n|yes/no)\]|\((?:y/n|yes/no)\)|\bpress (?:enter|return) to (?:continue|confirm|proceed)|\b(?:allow|continue|proceed)\?)[.:? ]*$`)

func inputHint(sessions []*Session, id string) bool {
	for _, s := range sessions {
		if s.ID != id || s.Status != "running" || s.Tool == "Shell" || s.OneShot != nil || s.Permission != nil {
			continue
		}
		tail := s.Output[max(0, len(s.Output)-1024):]
		line := strings.TrimSpace(string(terminalStyle.ReplaceAll(tail, nil)))
		line = line[strings.LastIndexAny(line, "\r\n")+1:]
		return promptEnding.MatchString(line)
	}
	return false
}
