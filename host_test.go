//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGPUUsage(t *testing.T) {
	root := t.TempDir()
	write := func(card, key, val string) {
		dir := filepath.Join(root, card, "device")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, key), []byte(val), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("card0", "gpu_busy_percent", "0\n")
	write("card0", "mem_info_vram_used", "15")
	write("card0", "mem_info_vram_total", "20")
	write("card1", "gpu_busy_percent", "invalid")
	write("card2", "gpu_busy_percent", "101")
	write("card0-DP-1", "gpu_busy_percent", "50")
	write("card3", "gpu_busy_percent", "85")
	write("card3", "mem_info_vram_total", "20")
	got := readGPUUsage(root)
	if len(got) != 2 || got[0] != (gpuUsage{Card: 0, Busy: 0, Used: 15, Total: 20}) || got[1] != (gpuUsage{Card: 3, Busy: 85}) {
		t.Fatal(got)
	}
}
