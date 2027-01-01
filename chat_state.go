package main

import (
	"encoding/json"
	"slices"
	"strings"
)

type chatState struct {
	CanFork                 bool `json:",omitempty"`
	Commands                []string
	Model                   string
	Used, Window, MaxOutput int
	Estimated               bool
	Jobs                    []chatJob
}

type chatJob struct {
	ID          string `json:"task_id"`
	Type        string `json:"task_type"`
	Description string `json:"description"`
	Background  *bool  `json:"is_backgrounded"`
	Usage       struct {
		Tokens int `json:"total_tokens"`
		Tools  int `json:"tool_uses"`
	} `json:"usage"`
}

func (s *chatState) update(line []byte) {
	var e struct {
		Type, Subtype, Model string
		CanFork              bool
		Parent               string   `json:"parent_tool_use_id"`
		Slash                []string `json:"slash_commands"`
		Terminal             []string `json:"terminal_slash_commands"`
		Commands             []struct{ Name string }
		Context              *struct {
			Used   int `json:"total_tokens"`
			Window int `json:"raw_max_tokens"`
		} `json:"context_usage"`
		Message struct {
			Model string
			Usage struct {
				Input int `json:"input_tokens"`
				Read  int `json:"cache_read_input_tokens"`
				Write int `json:"cache_creation_input_tokens"`
			}
		}
		ModelUsage map[string]struct{ ContextWindow, MaxOutputTokens int }
		Tasks      []chatJob
		Patch      chatJob
		chatJob
	}
	if json.Unmarshal(line, &e) != nil || e.Parent != "" && e.Type != "system" {
		return
	}
	switch e.Type {
	case "commands":
		s.CanFork = s.CanFork || e.CanFork
	case "system":
		switch e.Subtype {
		case "init":
			if modelID.MatchString(e.Model) {
				s.Model = e.Model
			}
		case "commands_changed":
		case "background_tasks_changed":
			s.Jobs = nil
			for _, j := range e.Tasks {
				background := true
				j.Background = &background
				s.job(j)
			}
			return
		case "task_notification":
			s.Jobs = slices.DeleteFunc(s.Jobs, func(j chatJob) bool { return j.ID == e.ID })
			return
		case "task_started", "task_progress", "task_updated":
			if e.Patch.Background != nil {
				e.Background = e.Patch.Background
			}
			s.job(e.chatJob)
			return
		default:
			return
		}
	case "assistant":
		if e.Context != nil {
			s.Used = e.Context.Used
			s.Window = e.Context.Window
			s.Estimated = false
		} else if u := e.Message.Usage; u.Input+u.Read+u.Write > 0 {
			s.Used = u.Input + u.Read + u.Write
			s.Estimated = true
			if modelID.MatchString(e.Message.Model) && e.Message.Model != s.Model {
				s.Model = e.Message.Model
				s.Window = 0
			}
		}
		return
	case "result":
		if m, ok := e.ModelUsage[s.Model]; ok {
			if s.Window == 0 {
				s.Window = m.ContextWindow
			}
			s.MaxOutput = m.MaxOutputTokens
		}
		return
	default:
		return
	}
	if e.Slash == nil && e.Commands == nil {
		return
	}
	s.Commands = nil
	for _, cmd := range e.Commands {
		e.Slash = append(e.Slash, strings.TrimPrefix(cmd.Name, "/"))
	}
	for _, n := range e.Slash {
		if len(s.Commands) >= 256 {
			break
		}
		if name, _ := slash("/" + n); name == n && n != "" && len(n) <= 96 && !strings.HasPrefix(n, "__") && !slices.Contains(e.Terminal, n) {
			s.Commands = append(s.Commands, n)
		}
	}
}
func (s *chatState) job(j chatJob) {
	if j.ID == "" || len(j.ID) > 128 {
		return
	}
	if len(j.Description) > 160 {
		runes := []rune(j.Description)
		j.Description = string(runes[:min(160, len(runes))])
	}
	if len(j.Type) > 64 {
		j.Type = ""
	}
	for i, old := range s.Jobs {
		if old.ID != j.ID {
			continue
		}
		if j.Description == "" {
			j.Description = old.Description
		}
		if j.Type == "" {
			j.Type = old.Type
		}
		if j.Background == nil {
			j.Background = old.Background
		}
		if j.Usage.Tokens == 0 && j.Usage.Tools == 0 {
			j.Usage = old.Usage
		}
		s.Jobs[i] = j
		return
	}
	if len(s.Jobs) < 32 {
		s.Jobs = append(s.Jobs, j)
	}
}
func (s chatState) snapshot() *chatState {
	s.Jobs = slices.Clone(s.Jobs)
	return &s
}
