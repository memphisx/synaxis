//go:build !controlplane

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientDoctor(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"SYNAXIS_WORKSPACE_ROOT", "SYNAXIS_WORKSPACE_STRICT", "SYNAXIS_GIT_REMOTES", "SYNAXIS_GIT_SOURCES", "SYNAXIS_WORKSPACE_GIT", "SYNAXIS_PROFILE_PRESETS_FILE"} {
		t.Setenv(key, "")
	}
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	var out bytes.Buffer
	if clientDoctor(&out) {
		t.Fatal("no harness")
	}
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\necho private-label 1.2.3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if !clientDoctor(&out) || !strings.Contains(out.String(), "Codex  1.2.3") || strings.Contains(out.String(), "private-label") {
		t.Fatal(out.String())
	}
	t.Setenv("SYNAXIS_PROFILE_PRESETS_FILE", filepath.Join(dir, "private-file"))
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "1")
	out.Reset()
	if clientDoctor(&out) || strings.Contains(out.String(), dir) || !strings.Contains(out.String(), "WORKSPACE_ROOT") || !strings.Contains(out.String(), "PRESETS_FILE") {
		t.Fatal(out.String())
	}
}
