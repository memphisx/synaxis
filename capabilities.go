//go:build !controlplane

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

var optionLine = regexp.MustCompile(`^\s*(?:-\w,\s*)?--([a-z][-a-z0-9]*)\b`)
var quotedModel = regexp.MustCompile(`['"]([a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127})['"]`)
var effortList = regexp.MustCompile(`[(\[{]((?:low|medium|high|xhigh|max)(?:[,| ]+(?:low|medium|high|xhigh|max))+)[)\]}]`)

// Extract only advertised values, never raw CLI text or environment settings.
func parseOptions(tool, help string) (toolOptions, bool) {
	var result toolOptions
	fields := map[string]string{}
	key := ""
	for _, line := range strings.Split(help, "\n") {
		if m := optionLine.FindStringSubmatch(line); m != nil {
			key = m[1]
			if tool == "Claude Code" && key == "fork-session" {
				result.ForkSession = true
			}
			if tool == "Claude Code" && key == "include-partial-messages" {
				result.PartialMessages = true
			}
		} else if strings.HasPrefix(strings.TrimSpace(line), "-") || strings.TrimSpace(line) == "" {
			key = ""
		}
		if tool == "Claude Code" && key == "input-format" && strings.Contains(line, "stream-json") {
			result.ImageStream = true
		}
		if key == "model" || key == "effort" {
			fields[key] += " " + strings.TrimSpace(line)
		}
	}
	if len(fields) == 0 && !result.PartialMessages && !result.ImageStream && !result.ForkSession {
		return toolOptions{}, false
	}
	for _, match := range quotedModel.FindAllStringSubmatch(fields["model"], 16) {
		if !slices.Contains(result.Models, match[1]) {
			result.Models = append(result.Models, match[1])
		}
	}
	if tool != "Hermes" && fields["effort"] != "" {
		result.Efforts = []string{"low", "medium", "high"}
		if m := effortList.FindStringSubmatch(fields["effort"]); m != nil {
			result.Efforts = nil
			for _, level := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ' ' || r == ',' || r == '|' }) {
				if !slices.Contains(result.Efforts, level) {
					result.Efforts = append(result.Efforts, level)
				}
			}
		}
	}
	return result, true
}

func probeOptions(ctx context.Context, tools []string) map[string]toolOptions {
	result := map[string]toolOptions{}
	for _, tool := range tools {
		args, ok := map[string][]string{"Codex": {"exec", "--help"}, "Claude Code": {"--help"}, "Hermes": {"chat", "--help"}}[tool]
		if !ok || ctx.Err() != nil {
			continue
		}
		dir, err := os.MkdirTemp("", "synaxis-options-")
		if err != nil {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		cmd := exec.CommandContext(probe, binaries[tool], args...)
		cmd.Dir, cmd.Env, cmd.WaitDelay = dir, profileEnv(dir), time.Second
		out, err := cmd.Output()
		native := false
		if tool == "Codex" && err == nil {
			probeServer := exec.CommandContext(probe, binaries[tool], "app-server", "--help")
			probeServer.Dir, probeServer.Env, probeServer.WaitDelay = dir, cmd.Env, time.Second
			help, e := probeServer.Output()
			native = e == nil && strings.Contains(string(help), "--listen") && strings.Contains(string(help), "stdio://")
		}
		if err == nil && len(out) <= 128*1024 {
			if opts, ok := parseOptions(tool, string(out)); ok || native {
				if tool == "Claude Code" && opts.ImageStream && strings.Contains(string(out), "--bare") && strings.Contains(string(out), "--strict-mcp-config") {
					if models := claudeModels(probe, dir); len(models) > 0 {
						opts.Models = models
					}
				}
				opts.AppServer = native
				result[tool] = opts
			}
		}
		cancel()
		os.RemoveAll(dir)
	}
	return result
}

// Initialize only the CLI control protocol in a disposable profile. There is
// no user turn, workspace context, sign-in check or provider request.
func claudeModels(ctx context.Context, dir string) []string {
	cmd := exec.CommandContext(ctx, binaries["Claude Code"], "--bare", "--print", "--verbose", "--output-format", "stream-json", "--input-format", "stream-json", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)
	cmd.Dir = dir
	cmd.Env = append(profileEnv(dir), "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	cmd.Stdin = strings.NewReader(`{"type":"control_request","request_id":"models","request":{"subtype":"initialize"}}` + "\n")
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	scanner := bufio.NewScanner(io.LimitReader(out, 512<<10))
	scanner.Buffer(nil, 256<<10)
	var models []string
	for scanner.Scan() {
		var event struct {
			Type     string
			Response struct {
				Subtype  string
				ID       string `json:"request_id"`
				Response struct{ Models []struct{ Value string } }
			}
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Type != "control_response" || event.Response.ID != "models" || event.Response.Subtype != "success" {
			continue
		}
		for _, m := range event.Response.Response.Models {
			if m.Value != "default" && modelID.MatchString(m.Value) && !slices.Contains(models, m.Value) && len(models) < 64 {
				models = append(models, m.Value)
			}
		}
	}
	out.Close()
	if cmd.Wait() != nil || scanner.Err() != nil {
		return nil
	}
	return models
}
