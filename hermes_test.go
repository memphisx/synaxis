//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHermesContinuation(t *testing.T) {
	const id = "20261009_151234_abcdef12"
	var r usageReader
	r.read("Hermes", []byte(`{"type":"result","exit_code":0,"session_id":"`+id+`","tokens":{"input":12,"output":3,"cache_read":4,"cache_write":5}}`), true)
	if !r.hermesSuccess || r.thread != id || *r.totals.Input != 12 || *r.totals.Output != 3 || *r.totals.Cached != 4 || *r.totals.CacheWrite != 5 {
		t.Fatal(r)
	}
	c := Command{Tool: "Hermes", Input: "hello", OneShot: &runOptions{}}
	args, err := clientArgs(c, id, true, "/tmp/test")
	if err != nil || strings.Join(args, " ") != "chat --oneshot --format stream-json --resume "+id+" --usage-file /tmp/test/usage.json --query Task:\nhello" {
		t.Fatal(args, err)
	}
	for _, bad := range []string{"latest", "--help", "/etc", "bad title"} {
		if _, err := clientArgs(c, bad, true, ""); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := clientArgs(c, id, false, ""); err == nil {
		t.Fatal("legacy CLI cannot resume")
	}
	var failed usageReader
	failed.read("Hermes", []byte(`{"type":"result","exit_code":1,"session_id":"`+id+`"}`), true)
	if failed.hermesSuccess || failed.thread != "" {
		t.Fatal(failed)
	}
}
func TestHermesCost(t *testing.T) {
	dir := t.TempDir()
	if hermesCost(dir) != nil {
		t.Fatal("missing report")
	}
	for _, input := range []string{`{"estimated_cost_usd":null}`, `{"estimated_cost_usd":-1}`, `{}`, `bad`, `{"estimated_cost_usd":0}`} {
		if err := os.WriteFile(filepath.Join(dir, "usage.json"), []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		n := hermesCost(dir)
		if (n != nil) != strings.Contains(input, ":0") {
			t.Fatal(input, n)
		}
	}
}

func TestHermesUsage(t *testing.T) {
	q := parseHermesQuotas([]byte(`{"details":["private"],"windows":[{"label":"Session","used_percent":37,"resets_at":"2026-09-19T21:00:00+00:00"},{"label":"Weekly","used_percent":12.5,"resets_at":null},{"label":"private","used_percent":0},{"used_percent":120},{"used_percent":-1},{"label":"no value"}]}`))
	if len(q) != 3 || q[0].Label != "Session" || q[0].Reset.IsZero() || q[1].Used != 13 || !q[1].Reset.IsZero() || q[2].Label != "Provider limit" {
		t.Fatal(q)
	}
	if parseHermesQuotas([]byte("unavailable")) != nil {
		t.Fatal("invalid output")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hermes"), []byte(`#!/bin/sh
test "$1 $2" = "usage --json" && test "$HERMES_HOME" = "$HOME" || exit 1
echo '{"windows":[{"label":"Weekly","used_percent":26}]}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := hermesQuotas(t.Context(), profileEnv(dir)); len(got) != 1 || got[0].Used != 26 {
		t.Fatal(got)
	}
}

func TestHermesGatewayContinuation(t *testing.T) {
	id := "local-" + strings.Repeat("9f", 32)
	var r usageReader
	r.read("Hermes", []byte(`{"type":"result","exit_code":0,"session_id":"`+id+`","text":"ok"}`), true)
	if r.thread != id || !r.hermesSuccess {
		t.Fatal("gateway session was discarded")
	}
	args, err := clientArgs(Command{Tool: "Hermes", OneShot: &runOptions{}, Input: "continue"}, id, true, "")
	if err != nil || !strings.Contains(strings.Join(args, " "), "--resume "+id+" ") {
		t.Fatal(args, err)
	}
	for _, bad := range []string{id + "a", id[:len(id)-1], "local-" + strings.Repeat("g", 64), "local-latest"} {
		if validThread("Hermes", bad) {
			t.Error("invalid gateway id accepted")
		}
	}
	if validThread("Codex", id) || validThread("Claude Code", id) {
		t.Fatal("gateway ID accepted by another harness")
	}
}

func TestHermesSignIn(t *testing.T) {
	now := time.Now().UTC()
	for raw, want := range map[string]string{
		"nous: logged out":                      "unconfirmed",
		"nous: logged out (detail)":             "unconfirmed",
		"other: logged in":                      "unavailable",
		"nous: logged in\n  client_id: private": "confirmed",
		"nous: logged in\n  expires_at: " + now.Add(30*time.Minute).Format(time.RFC3339): "expiring",
		"unknown": "unavailable",
	} {
		if got, _ := parseHermesSignIn("nous", raw, now); got != want {
			t.Fatal(got, want)
		}
	}
	if (profileDefaults{StatusProvider: "--help", WatchSignIn: true}).valid("Hermes") || (profileDefaults{WatchSignIn: true}).valid("Hermes") {
		t.Fatal("invalid status provider")
	}
}

func TestHermesInteractiveReview(t *testing.T) {
	id := "local-" + strings.Repeat("b", 64)
	var r usageReader
	r.read("Hermes", []byte(`{"type":"result","exit_code":1,"session_id":"`+id+`"}`), true)
	if r.thread != "" || r.hermesTerminal != id {
		t.Fatal("failed turn must only permit interactive review")
	}
	s := Session{ID: "old", Tool: "Hermes", Profile: "work", OneShot: &runOptions{}, HermesStream: true, CanResumeTerminal: true, Status: "exit status 1"}
	c := Command{Action: "start", Parent: "old", Open: "interactive", Profile: "other", Tool: "Shell"}
	next, ok := s.followUp(c)
	if !ok || next.Profile != "work" || next.Tool != "Hermes" {
		t.Fatal(next)
	}
	args, err := clientArgs(next, id, false, "")
	if err != nil || strings.Join(args, " ") != "chat --resume "+id {
		t.Fatal(args, err)
	}
	if _, err := clientArgs(next, "latest", false, ""); err == nil {
		t.Fatal("unbound conversation")
	}
	c.Input = "repeat"
	if _, ok := s.followUp(c); ok {
		t.Fatal("unexpected prompt")
	}
}
