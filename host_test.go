//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	got := readGPUUsage(root, nil)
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

func TestNvidiaAndDRM(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("SYNAXIS_KEY", "fixture")
	tool := filepath.Join(root, "nvidia-smi")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(tool, `#!/bin/sh
test -z "$SYNAXIS_KEY" || exit 1
test "$1" = "--query-gpu=index,pci.bus_id,utilization.gpu,memory.used,memory.total" || exit 2
test "$2" = "--format=csv,noheader,nounits" || exit 3
echo '0, 00000000:0A:00.0, 70, 512, 4096'
echo '1, 0000:0b:00.0, 0, [N/A], [N/A]'
echo '2, 0000:0c:00.0, [N/A], 0, 4096'
echo '3, 0000:0d:00.0, 101, 2, 20'
echo '4, 0000:0a:00.0, 20, 0, 10'
echo '0, 0000:0e:00.0, 20, 1, 10'
echo 'diagnostics'
`)
	for card, bus := range map[string]string{"card0": "0000:0c:00.0", "card1": "0000:0a:00.0"} {
		if err := os.Mkdir(filepath.Join(root, card), 0700); err != nil {
			t.Fatal(err)
		}
		device := filepath.Join(root, bus)
		if err := os.Mkdir(device, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(device, filepath.Join(root, card, "device")); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(device, "gpu_busy_percent"), "40")
	}
	got := readGPUUsage(root, nvidiaUsage(t.Context()))
	if len(got) != 3 || got[0] != (gpuUsage{NVIDIA: true, Card: 0, Busy: 70, Used: 512 << 20, Total: 4096 << 20}) || got[1] != (gpuUsage{NVIDIA: true, Card: 1}) || got[2] != (gpuUsage{Card: 0, Busy: 40}) {
		t.Fatal(got)
	}
	write(tool, "#!/bin/sh\necho '0, 0000:0a:00.0, 70, 512, 4096'\nexit 1\n")
	if got := readGPUUsage(root, nvidiaUsage(t.Context())); len(got) != 2 {
		t.Fatal(got)
	}
	if err := os.Remove(tool); err != nil {
		t.Fatal(err)
	}
	if got := nvidiaUsage(t.Context()); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestNvidiaDeviceLimit(t *testing.T) {
	var data strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&data, "%d,0000:%02x:00.0,100,11,10\n", i, i)
	}
	samples := parseNvidia(data.String())
	if len(samples) != 16 || samples[15].usage.Card != 15 || samples[0].usage.Total != 0 || samples[0].usage.Busy != 100 {
		t.Fatal(samples)
	}
}
