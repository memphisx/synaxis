//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestHostTrend(t *testing.T) {
	now := time.Now()
	h := &hostUsage{Sampled: now, Memory: 100, Available: 25}
	rows, ok := hostTrend(nil, h)
	if !ok || *rows[0].RAM != 75 || rows[0].CPU != nil {
		t.Fatal(rows)
	}
	h.Sampled = now.Add(time.Second)
	if _, ok := hostTrend(rows, h); ok {
		t.Fatal("sampled too frequently")
	}
	first := rows
	for i := 1; i <= 75; i++ {
		h.Sampled = now.Add(time.Duration(i) * time.Minute)
		rows, _ = hostTrend(rows, h)
	}
	if len(rows) != 60 || !first[0].Stamp.Equal(now) || !rows[0].Stamp.Equal(now.Add(16*time.Minute)) {
		t.Fatal("retention")
	}
	h.Sampled = now
	rows, _ = hostTrend(rows, h)
	if len(rows) != 1 {
		t.Fatal("clock rollback")
	}
}
