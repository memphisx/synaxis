//go:build !controlplane

package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only the profile name is advertised. Credentials stay in worker memory and
// travel to the isolated turn process over its stdin pipe.
type apiProfile struct {
	EditFiles                         []string            `json:",omitempty"`
	Tests                             map[string][]string `json:",omitempty"`
	Files                             []string
	Endpoint, Model, Key, System      string
	InputPerMillion, OutputPerMillion float64
}
type apiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type apiTurn struct {
	tools         []any
	input, output int64
	missingUsage  bool
	Config        apiProfile
	Thread        string
	History       []apiMessage
}

// Never continue a saved conversation against a changed provider configuration.
func (c apiProfile) identity() string {
	data, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func loadAPIProfiles(path string) (map[string]apiProfile, error) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Lstat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 256<<10 {
		return nil, errors.New("SYNAXIS_API_PROFILES must be a private regular file (0600) at an absolute path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profiles map[string]apiProfile
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if !json.Valid(data) || d.Decode(&profiles) != nil || len(profiles) == 0 || len(profiles) > 32 {
		return nil, errors.New("invalid API profiles file")
	}
	for name, c := range profiles {
		if !c.validActions() {
			return nil, errors.New("invalid editable filenames or test commands in API profile")
		}
		if len(c.Files) > 16 {
			return nil, errors.New("too many workspace filenames")
		}
		for _, name := range c.Files {
			if !apiFilename(name) {
				return nil, errors.New("invalid workspace filename")
			}
		}
		u, err := url.Parse(c.Endpoint)
		if !valid.MatchString(name) || !modelID.MatchString(c.Model) || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (u.Scheme != "http" || c.Key != "")) || strings.ContainsAny(c.Key, "\r\n") || c.InputPerMillion < 0 || c.OutputPerMillion < 0 {
			return nil, errors.New("invalid API profile, model, prices or endpoint (keys require HTTPS)")
		}
	}
	return profiles, nil
}
func (a *agent) prepareAPI(c Command, p, parent *proc, thread string) (io.Reader, error) {
	cfg, ok := a.apiProfiles[c.Profile]
	if !ok || (c.OneShot != nil && c.OneShot.Model != "" && c.OneShot.Model != cfg.Model) {
		return nil, errors.New("choose a configured API profile and its default model")
	}
	if cfg.hasTools() && a.launchRoot == nil {
		return nil, errors.New("file sharing requires a configured workspace root")
	}
	if parent != nil {
		p.messages = append(p.messages, parent.messages...)
	}
	if parent == nil || c.ForkAt != "" {
		var id [16]byte
		rand.Read(id[:])
		thread = fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	}
	p.messages = append(p.messages, apiMessage{"user", c.Input})
	// Attachments are transient. Persist only the operator's original prompt.
	history := p.messages
	if len(c.Attachments) > 0 {
		history = append([]apiMessage{}, history...)
		history[len(history)-1] = apiMessage{"user", c.textInput()}
	}
	data, err := json.Marshal(apiTurn{Config: cfg, Thread: thread, History: history})
	return bytes.NewReader(data), err
}

type apiResponse struct {
	Choices []struct {
		Delta struct {
			Content string
			Calls   []apiCall `json:"tool_calls"`
		}
		Finish string `json:"finish_reason"`
	}
	Usage *struct {
		Input  int64 `json:"prompt_tokens"`
		Output int64 `json:"completion_tokens"`
	}
	Error json.RawMessage
}

func (t apiTurn) run(client *http.Client, out *json.Encoder) error {
	cfg := t.Config
	var messages []any
	for _, msg := range t.History {
		messages = append(messages, msg)
	}
	messages = append(messages, t.tools...)
	if cfg.System != "" {
		messages = append([]any{apiMessage{"system", cfg.System}}, messages...)
	}
	payload := map[string]any{"messages": messages, "model": cfg.Model, "stream": true, "stream_options": map[string]bool{"include_usage": true}}
	if cfg.hasTools() && len(t.tools) < 6 {
		payload["tools"] = cfg.availableTools()
		payload["parallel_tool_calls"] = false
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid API endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Key)
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("cannot reach API endpoint")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("provider returned HTTP %d", res.StatusCode)
	}
	if len(t.tools) == 0 {
		out.Encode(map[string]any{"type": "thread.started", "thread_id": t.Thread})
	}
	var call apiCall
	var needsTool bool
	scan := bufio.NewScanner(io.LimitReader(res.Body, 8<<20))
	scan.Buffer(nil, 256<<10)
	var text strings.Builder
	var usage map[string]any
	finished := false
	for scan.Scan() {
		raw, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		if strings.TrimSpace(raw) == "[DONE]" {
			break
		}
		var event apiResponse
		if json.Unmarshal([]byte(raw), &event) != nil || len(event.Error) > 0 && string(event.Error) != "null" {
			return errors.New("provider stream failed")
		}
		if u := event.Usage; u != nil && u.Input >= 0 && u.Output >= 0 {
			t.input += u.Input
			t.output += u.Output
			usage = map[string]any{"input_tokens": t.input, "output_tokens": t.output}
			if cfg.InputPerMillion > 0 && cfg.OutputPerMillion > 0 {
				usage["estimated_usd"] = (float64(t.input)*cfg.InputPerMillion + float64(t.output)*cfg.OutputPerMillion) / 1e6
			}
		}
		if len(event.Choices) == 0 {
			continue
		}
		choice := event.Choices[0]
		for _, piece := range choice.Delta.Calls {
			if err := call.merge(piece); err != nil {
				return err
			}
		}
		if delta := choice.Delta.Content; delta != "" {
			if text.Len()+len(delta) > 64<<10 {
				return errors.New("reply exceeded 64 KiB")
			}
			text.WriteString(delta)
			out.Encode(map[string]any{"type": "agent.delta", "id": t.Thread, "text": delta})
		}
		if choice.Finish != "" {
			finished = choice.Finish == "stop"
			needsTool = choice.Finish == "tool_calls"
		}
	}
	if usage == nil {
		t.missingUsage = true
	}
	if scan.Err() == nil && needsTool && len(t.tools) < 6 {
		res.Body.Close()
		content, summary, err := t.perform(call, askLocal)
		if err != nil {
			return err
		}
		t.tools = append(t.tools, map[string]any{"role": "assistant", "content": text.String(), "tool_calls": []apiCall{call}}, map[string]any{"role": "tool", "tool_call_id": call.ID, "content": content})
		out.Encode(map[string]any{"type": "provider.summary", "text": summary})
		return t.run(client, out)
	}
	if t.missingUsage {
		usage = nil
	}
	if scan.Err() != nil || !finished || text.Len() == 0 {
		return errors.New("incomplete API reply, expected a Chat Completions event stream")
	}
	return out.Encode(map[string]any{"type": "turn.completed", "usage": usage})
}
func apiMain() {
	out := json.NewEncoder(os.Stdout)
	var t apiTurn
	if json.NewDecoder(os.Stdin).Decode(&t) != nil {
		os.Exit(1)
	}
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if err := t.run(client, out); err != nil {
		out.Encode(map[string]any{"type": "error", "message": err.Error()})
		os.Exit(1)
	}
}
