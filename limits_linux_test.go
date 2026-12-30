//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGroupControllerValues(t *testing.T) {
	dir := t.TempDir()
	limits := Limits{Mode: "cgroup", CPUPercent: 125, MemoryMiB: 256}
	if configureGroup(dir, limits) == nil {
		t.Fatal("missing controllers accepted")
	}
	for _, name := range []string{"cpu.max", "memory.max"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := configureGroup(dir, limits); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"cpu.max": "125000 100000", "memory.max": "268435456"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatal(name, string(data), err)
		}
	}
	if err := probeGroup(dir); err == nil {
		t.Fatal("accepted regular directory as cgroup")
	}
}

func TestDelegatedGroup(t *testing.T) {
	root := os.Getenv("SYNAXIS_TEST_CGROUP_ROOT")
	if root == "" {
		t.Skip("set SYNAXIS_TEST_CGROUP_ROOT to a delegated cgroup v2 subtree")
	}
	if err := probeGroup(root); err != nil {
		t.Fatal(err)
	}
}
