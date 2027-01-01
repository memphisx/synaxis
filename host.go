//go:build !controlplane

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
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
func (a *agent) monitorHost(ctx context.Context, home, name, server string) {
	var trend []hostSample
	var path string
	var failed bool
	if os.Getenv("SYNAXIS_HOST_HISTORY") == "1" {
		path = filepath.Join(home, ".synaxis", fmt.Sprintf("host-%s-%x.json", name, sha256.Sum256([]byte(server))))
		if raw, err := os.ReadFile(path); err == nil {
			if len(raw) > 32768 || json.Unmarshal(raw, &trend) != nil || len(trend) > 60 {
				trend = nil
				failed = true
			}
		} else if !os.IsNotExist(err) {
			failed = true
		}
	}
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
			usage.GPUs = readGPUUsage("/sys/class/drm", nvidiaUsage(ctx))
		}
		usage.Uptime, _ = host.UptimeWithContext(ctx)
		if averages, err := load.AvgWithContext(ctx); err == nil {
			usage.Load = &[3]float64{averages.Load1, averages.Load5, averages.Load15}
		}
		usage.Sampled = time.Now()
		if path != "" {
			if next, changed := hostTrend(trend, usage); changed {
				trend = next
				failed = saveJSON(path, trend) != nil
			}
			usage.Trend, usage.TrendError = trend, failed
		}
		if counters, err := hostnet.IOCountersWithContext(ctx, false); err == nil && len(counters) == 1 {
			usage.Network = networkSample(previous, counters[0], usage.Sampled.Sub(sampled))
			previous = &counters[0]
			sampled = usage.Sampled
		} else {
			previous = nil
		}
		a.Lock()
		if a.refreshTools {
			versions = nil
			a.refreshTools = false
		}
		a.harnessUpdaters = nil
		for tool, path := range harnessGrants(a.harnessPath) {
			if slices.Contains(a.tools, tool) && safeUpdater(path) {
				a.harnessUpdaters = append(a.harnessUpdaters, tool)
			}
		}
		slices.Sort(a.harnessUpdaters)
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
		if tool == "Synaxis" || tool == "Shell" || binaries[tool] == "" {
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
// PCI addresses are used only on the client to avoid reporting a GPU twice.
func readGPUUsage(root string, vendor []nvidiaSample) []gpuUsage {
	cards, _ := filepath.Glob(filepath.Join(root, "card[0-9]*"))
	var out []gpuUsage
	for _, sample := range vendor {
		out = append(out, sample.usage)
	}
	if len(out) >= 16 {
		return out[:16]
	}
	for _, card := range cards {
		n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(card), "card"))
		if err != nil {
			continue
		}
		if len(vendor) > 0 {
			if target, err := os.Readlink(filepath.Join(card, "device")); err == nil {
				bus := pciAddress(filepath.Base(target))
				if bus != "" && slices.ContainsFunc(vendor, func(sample nvidiaSample) bool { return sample.bus == bus }) {
					continue
				}
			}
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

func hostTrend(rows []hostSample, h *hostUsage) ([]hostSample, bool) {
	now := h.Sampled.UTC()
	if len(rows) > 0 && !rows[len(rows)-1].Stamp.After(now) && now.Sub(rows[len(rows)-1].Stamp) < time.Minute {
		return rows, false
	}
	out := slices.DeleteFunc(slices.Clone(rows), func(s hostSample) bool { return s.Stamp.After(now) || now.Sub(s.Stamp) >= time.Hour })
	out = append(out, hostPoint(h))
	return out[max(0, len(out)-60):], true
}

type nvidiaSample struct {
	bus   string
	usage gpuUsage
}

var pciPattern = regexp.MustCompile(`^(?:0000)?([0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7])$`)

func pciAddress(raw string) string {
	m := pciPattern.FindStringSubmatch(strings.ToLower(raw))
	if m == nil {
		return ""
	}
	return m[1]
}

func nvidiaUsage(ctx context.Context) []nvidiaSample {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probe, "nvidia-smi", "--query-gpu=index,pci.bus_id,utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits")
	cmd.Dir = "/"
	cmd.Env = []string{"LC_ALL=C"}
	cmd.WaitDelay = 250 * time.Millisecond
	out := &previewBuffer{max: 8192}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.partial {
		return nil
	}
	return parseNvidia(out.buf.String())
}

func parseNvidia(data string) []nvidiaSample {
	var samples []nvidiaSample
	for line := range strings.SplitSeq(data, "\n") {
		fields := strings.Split(line, ",")
		if len(fields) != 5 {
			continue
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		index, indexErr := strconv.ParseUint(fields[0], 10, 16)
		bus := pciAddress(fields[1])
		busy, busyErr := strconv.ParseUint(fields[2], 10, 8)
		if indexErr != nil || bus == "" || busyErr != nil || busy > 100 {
			continue
		}
		if slices.ContainsFunc(samples, func(s nvidiaSample) bool { return s.bus == bus || s.usage.Card == int(index) }) {
			continue
		}
		g := gpuUsage{Card: int(index), NVIDIA: true, Busy: int(busy)}
		used, usedErr := strconv.ParseUint(fields[3], 10, 32)
		total, totalErr := strconv.ParseUint(fields[4], 10, 32)
		if usedErr == nil && totalErr == nil && used <= total {
			g.Used, g.Total = used<<20, total<<20
		}
		samples = append(samples, nvidiaSample{bus, g})
		if len(samples) == 16 {
			break
		}
	}
	return samples
}
