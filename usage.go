//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Assemble bounded JSON lines independently of the rolling terminal replay.
// A long line is discarded through its delimiter, including any JSON suffix.
type usageReader struct {
	chat           chatState
	diagnostic     sessionDiagnostic
	answer         strings.Builder
	limits         map[string]claudeLimit
	issue          string
	failures       int
	hermesTerminal string
	hermesSuccess  bool
	thread         string
	line           []byte
	skip           bool
	totals         runUsage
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

func (r *usageReader) event(tool string) {
	var event struct {
		Report     json.RawMessage `json:"usage_report"`
		Diagnostic sessionDiagnostic
		Text       string
		Limit      json.RawMessage `json:"rate_limit_info"`
		IsError    bool            `json:"is_error"`
		Error      json.RawMessage
		Message    json.RawMessage
		Result     json.RawMessage
		Exit       *int `json:"exit_code"`
		Tokens     struct {
			Input, Output *int64
			Read          *int64 `json:"cache_read"`
			Write         *int64 `json:"cache_write"`
		}
		Thread  string `json:"thread_id"`
		Session string `json:"session_id"`
		Subtype string
		Type    string
		Usage   struct {
			Estimate *float64 `json:"estimated_usd"`
			Input    *int64   `json:"input_tokens"`
			Output   *int64   `json:"output_tokens"`
			Cached   *int64   `json:"cached_input_tokens"`
			Read     *int64   `json:"cache_read_input_tokens"`
			Write    *int64   `json:"cache_creation_input_tokens"`
		}
		Cost *float64 `json:"total_cost_usd"`
	}
	if json.Unmarshal(r.line, &event) != nil {
		return
	}
	if tool == "Claude Code" || event.Type == "commands" && (tool == "Hermes" || tool == "Codex") {
		r.chat.update(r.line)
	}
	if tool == "Synaxis" {
		if event.Type == "agent.delta" {
			r.answer.WriteString(event.Text)
		}
		if event.Type == "turn.completed" {
			r.totals.EstimatedUSD = event.Usage.Estimate
		}
		tool = "Codex" // shared structured event format
	}
	if tool == "Claude Code" && event.Type == "assistant" && len(event.Report) > 0 {
		r.claudeUsageReport(event.Report)
	}
	if tool == "Claude Code" && event.Type == "rate_limit_event" {
		r.claudeLimit(event.Limit)
		return
	}
	failed := event.Type == "error" || event.Type == "turn.failed" || event.Type == "result" && (event.IsError || strings.HasPrefix(event.Subtype, "error") || event.Exit != nil && *event.Exit != 0)
	if failed {
		r.failures++
		value := strings.ToLower(string(event.Error) + " " + string(event.Message) + " " + string(event.Result) + " " + event.Subtype)
		d := event.Diagnostic.safe()
		if d.Stage == "" {
			d = diagnose("provider", value)
		}
		if r.diagnostic.Stage == "" || d.HTTP != 0 || d.Reason != "" || d.Stage != "provider" {
			r.diagnostic = d
		}
		if issue := classifyIssue(value); issue != "" {
			r.issue = issue
		} else if r.failures >= 3 && r.issue == "" {
			r.issue = "repeated"
		}
	} else if event.Type == "turn.completed" || event.Type == "result" {
		r.issue = ""
		r.failures = 0
		r.diagnostic = sessionDiagnostic{}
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
		r.hermesTerminal = ""
		if !r.hermesSuccess && event.Exit != nil && validThread(tool, event.Session) {
			r.hermesTerminal = event.Session
		}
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

func containsIssue(value string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(value, word) {
			return true
		}
	}
	return false
}

func classifyIssue(value string) string {
	switch {
	case containsIssue(value, "insufficient_quota", "quota exceeded", "insufficient credits", "credit balance is too low", "usage limit", "usagelimitexceeded", "billing_error"):
		return "quota"
	case containsIssue(value, "error_max_turns", "max_turns_exceeded", "turn limit reached", "error_max_budget_usd", "run budget reached"):
		return "budget"
	case containsIssue(value, "overloaded_error", "serveroverloaded", "provider overloaded", "http 529", "temporarily overloaded", "server_is_overloaded"):
		return "overloaded"
	case containsIssue(value, "model_not_found", "modelnotfound", "unsupported_model", "model unavailable", "model is not supported", "model is not available"):
		return "model"
	case containsIssue(value, "rate_limit", "rate limit", "too many requests", "http 429"):
		return "rate"
	case containsIssue(value, "authentication_error", "authentication failed", "unauthorized", "token_expired", "invalid api key", "invalid_api_key", "not logged in", "login required", "token expired", "not_logged_in", "not authenticated", "please run /login", "http 401", "status 401", "401 unauthorized", "refresh_token_reused", "refresh token expired"):
		return "auth"
	case containsIssue(value, "connection_error", "connection refused", "connection timed out", "network_error", "network connection lost", "httpconnect", "streamdisconnected", "response_stream_disconnected", "stream disconnected", "failed to lookup address", "dns error", "certificate verify failed", "cannot reach api endpoint"):
		return "network"
	case containsIssue(value, "context_length_exceeded", "context window", "contextwindowexceeded", "context limit", "prompt is too long", "input too long"):
		return "context"
	}
	return ""
}
