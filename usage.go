//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"regexp"
)

// Assemble bounded JSON lines independently of the rolling terminal replay.
// A long line is discarded through its delimiter, including any JSON suffix.
type usageReader struct {
	hermesSuccess bool
	thread        string
	line          []byte
	skip          bool
	totals        runUsage
}

const usageLineLimit = 256 << 10

func (r *usageReader) read(tool string, data []byte, eof bool) {
	for len(data) > 0 || eof {
		part, rest, complete := bytes.Cut(data, []byte{'\n'})
		if len(r.line)+len(part) > usageLineLimit {
			r.skip = true
		}
		if !r.skip {
			r.line = append(r.line, part...)
		}
		if !complete && !eof {
			return
		}
		if !r.skip {
			r.event(tool)
		}
		r.line = nil
		r.skip = false
		if !complete {
			return
		}
		data = rest
	}
}

var threadID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func (r *usageReader) event(tool string) {
	var event struct {
		Exit   *int `json:"exit_code"`
		Tokens struct {
			Input, Output *int64
			Read          *int64 `json:"cache_read"`
			Write         *int64 `json:"cache_write"`
		}
		Thread  string `json:"thread_id"`
		Session string `json:"session_id"`
		Subtype string
		Type    string
		Usage   struct {
			Input  *int64 `json:"input_tokens"`
			Output *int64 `json:"output_tokens"`
			Cached *int64 `json:"cached_input_tokens"`
			Read   *int64 `json:"cache_read_input_tokens"`
			Write  *int64 `json:"cache_creation_input_tokens"`
		}
		Cost *float64 `json:"total_cost_usd"`
	}
	if json.Unmarshal(r.line, &event) != nil {
		return
	}
	if r.thread == "" {
		if tool == "Codex" && event.Type == "thread.started" && threadID.MatchString(event.Thread) {
			r.thread = event.Thread
		}
		if tool == "Claude Code" && ((event.Type == "system" && event.Subtype == "init") || event.Type == "result") && threadID.MatchString(event.Session) {
			r.thread = event.Session
		}
	}
	u := event.Usage
	switch {
	case tool == "Hermes" && event.Type == "result":
		r.hermesSuccess = event.Exit != nil && *event.Exit == 0
		if r.hermesSuccess && validThread(tool, event.Session) {
			r.thread = event.Session
		}
		var result runUsage
		addTokens(&result.Input, event.Tokens.Input)
		addTokens(&result.Output, event.Tokens.Output)
		addTokens(&result.Cached, event.Tokens.Read)
		addTokens(&result.CacheWrite, event.Tokens.Write)
		r.totals = result
	case tool == "Codex" && event.Type == "turn.completed":
		addTokens(&r.totals.Input, u.Input)
		addTokens(&r.totals.Output, u.Output)
		addTokens(&r.totals.Cached, u.Cached)
	case tool == "Claude Code" && event.Type == "result":
		// Claude reports a cumulative result for the whole invocation.
		var result runUsage
		addTokens(&result.Input, u.Input)
		addTokens(&result.Output, u.Output)
		addTokens(&result.Cached, u.Read)
		addTokens(&result.CacheWrite, u.Write)
		if event.Cost != nil && *event.Cost >= 0 {
			result.USD = event.Cost
		}
		if result != (runUsage{}) {
			r.totals = result
		}
	}
}
func addTokens(dst **int64, n *int64) {
	if n == nil || *n < 0 {
		return
	}
	var total int64
	if *dst != nil {
		total = **dst
	}
	if *n > (1<<53)-1-total {
		return
	}
	total += *n
	*dst = &total
}
