//go:build !controlplane

package main

import (
	"context"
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
	if len(fields) == 0 && !result.PartialMessages && !result.ImageStream {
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
		cancel()
		os.RemoveAll(dir)
		if err == nil && len(out) <= 128*1024 {
			if opts, ok := parseOptions(tool, string(out)); ok || native {
				opts.AppServer = native
				result[tool] = opts
			}
		}
	}
	return result
}
