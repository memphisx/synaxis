//go:build !controlplane

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLaunchPresets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "presets.json")
	exe := filepath.Join(dir, "fixture")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"Claude Code", "Codex", "Hermes"} {
		t.Run(tool, func(t *testing.T) {
			p := launchPreset{Tool: tool, Env: map[string]string{"TZ": "Etc/UTC"}}
			if tool != "Hermes" {
				p.MCP = exe
			}
			raw, _ := json.Marshal(launchPresets{"review": p})
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			presets, err := readPresets(path)
			if err != nil {
				t.Fatal(err)
			}
			a := agent{root: dir, tools: []string{tool}, presets: presets}
			if _, err := ensureProfile(dir, tool, "test"); err != nil {
				t.Fatal(err)
			}
			c := Command{ID: "edit", Tool: tool, Profile: "test", Operation: "defaults", Defaults: &profileDefaults{Preset: "review"}}
			if msg := a.editProfile(c); msg != "" {
				t.Fatal(msg)
			}
			report, _ := json.Marshal(a.machineInfo())
			if strings.Contains(string(report), exe) || strings.Contains(string(report), "Etc/UTC") || !strings.Contains(string(report), "review") {
				t.Fatal("invalid advertisement")
			}
			base, err := a.launchEnv(tool, "test")
			if err != nil || slices.Contains(base, "TZ=Etc/UTC") {
				t.Fatal("preset in login environment")
			}
			args, env, err := a.applyPreset(c, []string{"run"}, base)
			if err != nil || !slices.Contains(env, "TZ=Etc/UTC") || args[len(args)-1] != "run" {
				t.Fatal(args, err)
			}
			switch tool {
			case "Claude Code":
				if args[0] != "--mcp-config" || !json.Valid([]byte(args[1])) || !strings.Contains(args[1], exe) {
					t.Fatal(args)
				}
			case "Codex":
				if args[0] != "-c" || !strings.Contains(args[1], exe) {
					t.Fatal(args)
				}
			case "Hermes":
				if len(args) != 1 {
					t.Fatal(args)
				}
			}
			a.presets = nil
			if _, _, err := a.applyPreset(c, nil, nil); err == nil || a.editProfile(c) == "" {
				t.Fatal("missing preset accepted")
			}
			c.Defaults.Preset = ""
			if msg := a.editProfile(c); msg != "" {
				t.Fatal(msg)
			}
		})
	}
}
func TestRejectInvalidPresets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	for _, raw := range []string{`{"x":{"Tool":"Codex","MCP":"./tool"}}`, `{"x":{"Tool":"Hermes","MCP":"/bin/sh"}}`, `{"x":{"Tool":"Codex","Env":{"PATH":"unsafe"}}}`, `{"x":{"Tool":"Claude Code","Env":{"CLAUDE_CONFIG_DIR":"unsafe"}}}`, `{"x":{"Tool":"Codex","Env":{"LD_PRELOAD":"unsafe"}}}`, `{"x":{"Tool":"Codex","Flags":["unsafe"]}}`, `{}{}`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readPresets(path); err == nil {
			t.Fatal(raw)
		}
	}
}
