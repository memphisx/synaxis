//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMachineProfiles(t *testing.T) {
	a := agent{root: t.TempDir(), tools: []string{"Codex", "Claude Code", "Hermes"}}
	for _, dir := range []string{"Codex/work/private", "Codex/dev", "Codex/.hidden", "Codex/bad name", "Shell/unavailable"} {
		if err := os.MkdirAll(filepath.Join(a.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(a.root, "Codex", "settings"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Codex/link", "Hermes"} {
		if err := os.Symlink(filepath.Join(a.root, "Codex", "work"), filepath.Join(a.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	info := a.machineInfo()
	if info.CPUs < 1 || info.OS == "" || info.Arch == "" || len(info.Profiles) != 2 || info.Profiles["Claude Code"] == nil || !slices.Equal(info.Profiles["Codex"], []string{"dev", "work"}) {
		t.Fatalf("unexpected inventory: %+v", info)
	}
	for i := range 70 {
		if err := os.MkdirAll(filepath.Join(a.root, "Claude Code", fmt.Sprintf("test-%02d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.machineInfo().Profiles["Claude Code"]) != 64 {
		t.Fatal("expected bounded profile list")
	}
}
