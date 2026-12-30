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
