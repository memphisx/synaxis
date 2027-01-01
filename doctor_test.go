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

func TestDoctorCapabilities(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("PRIVATE_TEST", "sensitive")
	for _, tc := range []struct{ tool, flags, want string }{
		{"Codex", "--json", "and resume"},
		{"Claude Code", "--print --output-format stream-json", "Resume support unconfirmed"},
		{"Hermes", "--oneshot --format stream-json --resume", "and resume"},
		{"Claude Code", "--resume", "Structured chat unconfirmed"},
	} {
		script := "#!/bin/sh\n[ -z \"$PRIVATE_TEST\" ] && [ \"$HOME\" = \"$CODEX_HOME\" ] || exit 1\necho private " + tc.flags + "\n"
		if err := os.WriteFile(filepath.Join(dir, binaries[tc.tool]), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		doctorChat(&out, tc.tool)
		if !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "private") {
			t.Fatal(out.String())
		}
	}
}
