//go:build !controlplane

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Only the names cross the client boundary. A preset cannot supply shell
// arguments, replace the profile home or redirect provider credentials.
type launchPreset struct {
	Tool string
	Env  map[string]string
	MCP  string
}
type launchPresets map[string]launchPreset

var presetCommand = regexp.MustCompile(`^[a-zA-Z0-9_./ -]+$`)

func readPresets(path string) (launchPresets, error) {
	if path == "" {
		return nil, nil
	}
	invalid := errors.New("invalid client launch presets file")
	if !filepath.IsAbs(path) {
		return nil, invalid
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 65536 {
		return nil, invalid
	}
	d := json.NewDecoder(io.LimitReader(f, 65537))
	d.DisallowUnknownFields()
	var all launchPresets
	if d.Decode(&all) != nil || d.Decode(new(any)) != io.EOF || all == nil || len(all) > 32 {
		return nil, invalid
	}
	for name, p := range all {
		if !valid.MatchString(name) || strings.EqualFold(name, "Standard") || !slices.Contains([]string{"Claude Code", "Codex", "Hermes"}, p.Tool) || len(p.Env) == 0 && p.MCP == "" {
			return nil, invalid
		}
		for k, v := range p.Env {
			if !slices.Contains([]string{"TZ", "NO_COLOR", "CI", "OMP_NUM_THREADS", "OPENBLAS_NUM_THREADS", "MKL_NUM_THREADS"}, k) || len(v) > 128 || strings.ContainsAny(v, "\x00\r\n") {
				return nil, invalid
			}
		}
		if p.MCP != "" {
			if p.Tool == "Hermes" || !filepath.IsAbs(p.MCP) || filepath.Clean(p.MCP) != p.MCP || !presetCommand.MatchString(p.MCP) {
				return nil, invalid
			}
			exe, err := os.Stat(p.MCP)
			if err != nil || !exe.Mode().IsRegular() || exe.Mode().Perm()&0111 == 0 || exe.Mode().Perm()&0022 != 0 {
				return nil, invalid
			}
		}
	}
	return all, nil
}
func (all launchPresets) names() map[string][]string {
	out := map[string][]string{}
	for name, p := range all {
		out[p.Tool] = append(out[p.Tool], name)
	}
	for _, names := range out {
		slices.Sort(names)
	}
	return out
}
func (all launchPresets) servers() map[string][]string {
	selected := launchPresets{}
	for name, p := range all {
		if p.MCP != "" {
			selected[name] = p
		}
	}
	return selected.names()
}
func (a *agent) applyPreset(c Command, args, env []string) ([]string, []string, error) {
	if c.Tool == "Shell" || linkName(a.root, c.Tool, c.Profile) || c.Open == "join" || c.Open == "agents" || c.Open == "attach" {
		return args, env, nil
	}
	d := loadProfileDefaults(filepath.Join(a.root, c.Tool, c.Profile), c.Tool)
	if !d.available(&machineInfo{Presets: a.presets.names(), MCPServers: a.presets.servers()}, c.Tool) {
		return nil, nil, errors.New("Launch preset or MCP server unavailable. Review profile defaults.")
	}
	p := a.presets[d.Preset]
	for k, v := range p.Env {
		env = append(env, k+"="+v)
	}
	servers := map[string]any{}
	add := func(id, path string) {
		if c.Tool == "Codex" {
			args = append([]string{"-c", "mcp_servers." + id + ".command=" + strconv.Quote(path)}, args...)
		} else {
			servers[id] = map[string]any{"command": path, "args": []string{}}
		}
	}
	if p.MCP != "" {
		add("synaxis_preset", p.MCP)
	}
	for _, name := range d.MCPServers {
		add("synaxis_extra_"+name, a.presets[name].MCP)
	}
	if len(servers) > 0 {
		config, _ := json.Marshal(map[string]any{"mcpServers": servers})
		args = append([]string{"--mcp-config", string(config)}, args...)
	}
	return args, env, nil
}
