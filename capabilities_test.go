//go:build !controlplane

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestProbeOptions(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "claude"), []byte(`#!/bin/sh
test "$1" = --help && test "$HOME" -ef "." && test -z "$EXTRA_TEST_VAR" || exit 1
echo "  --model <model> alias 'demo' or 'other'"
echo "  --other 'unrelated'"
echo "  --effort <level>"
echo "                   (low, medium, high, xhigh, max)"
`), 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("EXTRA_TEST_VAR", "private")
	got := probeOptions(context.Background(), []string{"Claude Code", "Shell", "Codex"})
	opt := got["Claude Code"]
	if len(got) != 1 || !slices.Equal(opt.Models, []string{"demo", "other"}) || !slices.Equal(opt.Efforts, []string{"low", "medium", "high", "xhigh", "max"}) {
		t.Fatal(got)
	}
}
func TestCLIOptions(t *testing.T) {
	if _, ok := parseOptions("Codex", "try --model"); ok {
		t.Fatal("unrecognized help")
	}
	got, ok := parseOptions("Codex", "  -m, --model <MODEL>\n  --effort <LEVEL>")
	if !ok || len(got.Models) != 0 || len(got.Efforts) != 3 {
		t.Fatal(got)
	}
	if (&runOptions{Effort: "max"}).valid("Codex") || !(&runOptions{Effort: "max"}).valid("Claude Code") {
		t.Fatal("provider effort validation")
	}
}

func TestClaudeCatalogue(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "claude"), []byte(`#!/bin/sh
if [ "$1" = "--help" ]; then
 echo '--model "fallback"'
 echo '--input-format stream-json'
 echo '--bare'
 echo '--strict-mcp-config'
 exit
fi
test "$1" = --bare && test "$HOME" -ef "." && test "$CLAUDE_CONFIG_DIR" -ef "." || exit 1
read -r init
case "$init" in *initialize*) ;; *) exit 3;; esac
echo '{"type":"control_response","response":{"request_id":"other","subtype":"success","response":{"models":[{"value":"ignore"}]}}}'
echo '{"type":"control_response","response":{"request_id":"models","subtype":"success","response":{"account":"private","models":[{"value":"default"},{"value":"demo","description":"private"},{"value":"demo"},{"value":"not a model"},{"value":"other"}]}}}'
`), 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	opts := probeOptions(t.Context(), []string{"Claude Code"})["Claude Code"]
	if !slices.Equal(opts.Models, []string{"demo", "other"}) {
		t.Fatal(opts)
	}
}
func TestInstalledClaudeCatalogue(t *testing.T) {
	if os.Getenv("SYNAXIS_TEST_CLAUDE") != "1" {
		t.Skip("requires installed Claude Code with bare mode")
	}
	opts := probeOptions(t.Context(), []string{"Claude Code"})["Claude Code"]
	if len(opts.Models) == 0 {
		t.Fatal("empty catalogue")
	}
	t.Log("available CLI choices", len(opts.Models))
}
