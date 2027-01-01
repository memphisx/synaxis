//go:build !controlplane

package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func codexCommand(name, arg, thread string) (string, rpcMap) {
	p := rpcMap{"threadId": thread}
	switch name {
	case "apps":
		return "app/list", p
	case "permissions":
		return "permissionProfile/list", rpcMap{}
	case "hooks":
		return "hooks/list", rpcMap{}
	case "plugins":
		return "plugin/list", rpcMap{}
	case "experimental":
		return "experimentalFeature/list", rpcMap{}
	case "compact":
		return "thread/compact/start", p
	case "review":
		target := rpcMap{"type": "uncommittedChanges"}
		if arg != "" {
			target = rpcMap{"type": "custom", "instructions": arg}
		}
		p["target"] = target
		return "review/start", p
	case "rename":
		p["name"] = arg
		return "thread/name/set", p
	case "goal":
		switch arg {
		case "":
			return "thread/goal/get", p
		case "pause", "resume":
			p["origin"] = "user"
			p["status"] = map[string]string{"pause": "paused", "resume": "active"}[arg]
			return "thread/goal/set", p
		case "clear":
			return "thread/goal/clear", p
		default:
			p["objective"] = arg
			p["origin"] = "user"
			return "thread/goal/set", p
		}
	case "mcp":
		return "mcpServerStatus/list", rpcMap{}
	case "status", "usage":
		return "account/rateLimits/read", rpcMap{}
	case "model", "models":
		return "model/list", rpcMap{}
	default:
		return "skills/list", rpcMap{}
	}
}

// Never forward a raw RPC response (it can include account and filesystem data).
func codexReply(method, name, arg string, data json.RawMessage, publish func([]rpcMap)) (string, []rpcMap) {
	var r struct {
		Cleared      bool
		NextCursor   string
		Marketplaces []struct {
			Plugins []struct {
				Name               string
				Enabled, Installed bool
			}
		}
		Data []struct {
			ID                 string
			Enabled, IsEnabled bool
			Hooks              []struct {
				EventName string
				Enabled   bool
			}
			Name, Model, AuthStatus string
			Skills                  []struct {
				Name, Path string
				Enabled    bool
			}
		}
		Goal *struct {
			Objective, Status string
			TokensUsed        int
		}
		RateLimits struct {
			Primary, Secondary *struct {
				UsedPercent        float64
				WindowDurationMins int
			}
		}
	}
	if json.Unmarshal(data, &r) != nil {
		return "Unreadable command response.", nil
	}
	var lines []string
	switch method {
	case "permissionProfile/list", "app/list", "experimentalFeature/list", "hooks/list":
		for _, d := range r.Data {
			switch method {
			case "hooks/list":
				for _, h := range d.Hooks {
					lines = append(lines, commandState(h.EventName, h.Enabled))
				}
			case "permissionProfile/list":
				lines = append(lines, d.ID)
			default:
				lines = append(lines, commandState(d.Name, d.Enabled || d.IsEnabled))
			}
		}
	case "plugin/list":
		for _, market := range r.Marketplaces {
			for _, plugin := range market.Plugins {
				if plugin.Installed {
					lines = append(lines, commandState(plugin.Name, plugin.Enabled))
				}
			}
		}
	case "thread/name/set":
		return "Conversation renamed to " + arg, nil
	case "thread/goal/clear":
		if !r.Cleared {
			return "No active goal.", nil
		}
		return "Goal cleared.", nil
	case "thread/goal/get", "thread/goal/set":
		if r.Goal == nil {
			return "No active goal.", nil
		}
		return fmt.Sprintf("%s · %s · %d tokens", r.Goal.Objective, r.Goal.Status, r.Goal.TokensUsed), nil
	case "account/rateLimits/read":
		if w := r.RateLimits.Primary; w != nil {
			lines = append(lines, fmt.Sprintf("%d min · %.1f%% used", w.WindowDurationMins, w.UsedPercent))
		}
		if w := r.RateLimits.Secondary; w != nil {
			lines = append(lines, fmt.Sprintf("%d min · %.1f%% used", w.WindowDurationMins, w.UsedPercent))
		}
	case "model/list", "mcpServerStatus/list":
		for _, d := range r.Data {
			if method == "model/list" {
				lines = append(lines, d.Model)
			} else {
				lines = append(lines, d.Name+" · "+d.AuthStatus)
			}
		}
	case "skills/list":
		var selected string
		commands := []rpcMap{}
		for _, d := range r.Data {
			for _, s := range d.Skills {
				if !s.Enabled || s.Path == "" {
					continue
				}
				if n, _ := slash("/" + s.Name); n == "" || n != s.Name || len(n) > 96 {
					continue
				}
				if name != "skills" && name == s.Name && selected == "" {
					selected = s.Path
				}
				if len(commands) < 256 {
					commands = append(commands, rpcMap{"name": s.Name})
				}
				lines = append(lines, "/"+s.Name)
			}
		}
		publish(commands)
		if selected != "" {
			return "", []rpcMap{{"type": "text", "text": strings.TrimSpace("$" + name + " " + arg)}, {"type": "skill", "name": name, "path": selected}}
		}
		if name != "skills" {
			return "Unknown Codex command or disabled skill. Use /skills to list enabled skills.", nil
		}
	}
	if r.NextCursor != "" {
		lines = append(lines, "Showing the first page of results.")
	}
	if len(lines) == 0 {
		return "No entries reported by Codex.", nil
	}
	return strings.Join(lines, "\n"), nil
}

func commandState(name string, enabled bool) string {
	if enabled {
		return name + " · enabled"
	}
	return name + " · disabled"
}
