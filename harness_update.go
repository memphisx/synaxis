//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

// The dashboard can select a provider, never the executable or its arguments.
// Scope each grant to the paired installation and re-read before execution.
func harnessPolicy(home, name, server string) string {
	return filepath.Join(home, ".synaxis", "harness-"+pairDigest(name+"\x00"+server)+".json")
}
func harnessGrants(path string) map[string]string {
	m := map[string]string{}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]string{}
	}
	return m
}
func configureHarness(args []string) error {
	if len(args) < 2 || providerTool(args[1]) == "" || !(args[0] == "allow" && len(args) == 3 || args[0] == "disable" && len(args) == 2) {
		return errors.New("usage: synaxis harness allow codex|claude|hermes /absolute/updater or harness disable TOOL")
	}
	s, err := installedService()
	if err != nil {
		return err
	}
	path := harnessPolicy(s.home, s.name, s.server)
	grants := harnessGrants(path)
	tool := providerTool(args[1])
	if args[0] == "disable" {
		delete(grants, tool)
	} else {
		if !safeUpdater(args[2]) {
			return errors.New("expected an absolute, executable regular file without group or world write access")
		}
		grants[tool] = args[2]
	}
	return saveJSON(path, grants)
}
func safeUpdater(path string) bool {
	fi, err := os.Lstat(path)
	return filepath.IsAbs(path) && err == nil && fi.Mode().IsRegular() && fi.Mode()&0022 == 0 && fi.Mode()&0111 != 0
}
func (a *agent) upgradingHarness() bool { return a.harnessResult != nil && a.harnessResult.Running }
func (a *agent) updateHarness(c Command) {
	if a.upgradingHarness() {
		return
	}
	tool := c.Tool
	path := harnessGrants(a.harnessPath)[tool]
	refuse := func() {
		a.harnessResult = &harnessUpdate{Tool: tool, Message: "Update unavailable. Check local approval and wait for sessions and sign-ins to finish."}
		a.notify()
	}
	if !safeUpdater(path) || !slices.Contains(a.tools, tool) || a.updateDrain || a.loggingIn() || a.check != nil && a.check.State == "checking" {
		refuse()
		return
	}
	for _, p := range a.jobs {
		if p.Status == "running" {
			refuse()
			return
		}
	}
	a.harnessResult = &harnessUpdate{Tool: tool, Running: true, Message: "Updating " + tool + "…"}
	a.notify()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		before := toolVersions(ctx, []string{tool})[tool]
		home, _ := os.UserHomeDir()
		cmd := exec.CommandContext(ctx, path)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=en_US.UTF-8"}
		cmd.WaitDelay = time.Second
		err := cmd.Run()
		after := toolVersions(context.Background(), []string{tool})[tool]
		msg := fmt.Sprintf("%s updated from %s to %s.", tool, before, after)
		if before == after {
			msg = tool + " remains at " + after + "."
		}
		if before == "" {
			msg = tool + " now reports " + after + "."
		}
		if err != nil || after == "" {
			msg = "Update or version check failed. Check the local installer before retrying."
		}
		var features hermesFeatures
		if tool == "Hermes" {
			features = probeHermes()
		}
		a.Lock()
		if tool == "Hermes" {
			a.hermes = features
		}
		a.refreshTools = true
		a.harnessResult = &harnessUpdate{Tool: tool, Message: msg}
		a.Unlock()
		a.notify()
	}()
}
