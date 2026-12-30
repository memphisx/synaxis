//go:build !controlplane

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	hostnet "github.com/shirou/gopsutil/v4/net"
)

// Sample separately from process limit enforcement, including when a filesystem
// query is slow. Publish an immutable snapshot without mount or device names.
func (a *agent) monitorHost(ctx context.Context, home string) {
	var previous *hostnet.IOCountersStat
	var sampled time.Time
	var versions map[string]string
	var options map[string]toolOptions
	ticks := time.NewTicker(10 * time.Second)
	defer ticks.Stop()
	for {
		usage := &hostUsage{Versions: versions, Options: options}
		if v, err := cpu.PercentWithContext(ctx, 200*time.Millisecond, false); err == nil && len(v) == 1 {
			usage.CPU = &v[0]
		}
		if v, err := mem.VirtualMemoryWithContext(ctx); err == nil {
			usage.Memory = v.Total
			usage.Available = v.Available
		}
		if v, err := disk.UsageWithContext(ctx, home); err == nil {
			usage.Disk = v.Total
			usage.Free = v.Free
		}
		if runtime.GOOS == "linux" {
			usage.GPUs = readGPUUsage("/sys/class/drm")
		}
		usage.Uptime, _ = host.UptimeWithContext(ctx)
		if averages, err := load.AvgWithContext(ctx); err == nil {
			usage.Load = &[3]float64{averages.Load1, averages.Load5, averages.Load15}
		}
		usage.Sampled = time.Now()
		if counters, err := hostnet.IOCountersWithContext(ctx, false); err == nil && len(counters) == 1 {
			usage.Network = networkSample(previous, counters[0], usage.Sampled.Sub(sampled))
			previous = &counters[0]
			sampled = usage.Sampled
		} else {
			previous = nil
		}
		a.Lock()
		a.host = usage
		a.Unlock()
		a.notify()
		if versions == nil {
			versions = toolVersions(ctx, a.tools)
			options = probeOptions(ctx, a.tools)
			next := *usage
			next.Options = options
			next.Versions = versions
			a.Lock()
			a.host = &next
			a.Unlock()
			a.notify()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
		}
	}
}

var versionPattern = regexp.MustCompile(`\b[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}\b`)

func toolVersions(ctx context.Context, tools []string) map[string]string {
	versions := map[string]string{}
	dir, err := os.MkdirTemp("", "synaxis-version-")
	if err != nil {
		return versions
	}
	defer os.RemoveAll(dir)
	for _, tool := range tools {
		if tool == "Shell" || binaries[tool] == "" {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 3*time.Second)
		cmd := exec.CommandContext(probe, binaries[tool], "--version")
		cmd.Dir = dir
		cmd.Env = profileEnv(dir)
		cmd.WaitDelay = time.Second
		out, err := cmd.Output()
		cancel()
		if err == nil && len(out) <= 1024 {
			if version := versionPattern.Find(out); version != nil {
				versions[tool] = string(version)
			}
		}
	}
	return versions
}

func networkSample(prev *hostnet.IOCountersStat, cur hostnet.IOCountersStat, elapsed time.Duration) *networkRate {
	if prev == nil || elapsed <= 0 || cur.BytesRecv < prev.BytesRecv || cur.BytesSent < prev.BytesSent {
		return nil
	}
	return &networkRate{Receive: uint64(float64(cur.BytesRecv-prev.BytesRecv) / elapsed.Seconds()), Send: uint64(float64(cur.BytesSent-prev.BytesSent) / elapsed.Seconds())}
}

// DRM exposes these optional counters on some Linux drivers, including AMDGPU.
// Missing counters stay unavailable. No vendor binaries or device IDs are needed.
func readGPUUsage(root string) []gpuUsage {
	cards, _ := filepath.Glob(filepath.Join(root, "card[0-9]*"))
	var out []gpuUsage
	for _, card := range cards {
		n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(card), "card"))
		if err != nil {
			continue
		}
		read := func(name string) (uint64, bool) {
			b, err := os.ReadFile(filepath.Join(card, "device", name))
			if err != nil {
				return 0, false
			}
			v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
			return v, err == nil
		}
		busy, ok := read("gpu_busy_percent")
		if !ok || busy > 100 {
			continue
		}
		g := gpuUsage{Card: n, Busy: int(busy)}
		used, uok := read("mem_info_vram_used")
		if total, tok := read("mem_info_vram_total"); uok && tok && used <= total {
			g.Used, g.Total = used, total
		}
		out = append(out, g)
		if len(out) >= 16 {
			break
		}
	}
	return out
}
