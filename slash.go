package main

import (
	"regexp"
	"strings"
)

// Absolute paths and multiline pasted code aren't command names.
var slashPattern = regexp.MustCompile(`^/([[:alnum:]_][[:alnum:]_.:-]*)(?:[ \t]+|$)`)

func slash(input string) (string, string) {
	m := slashPattern.FindStringSubmatch(input)
	if m == nil {
		return "", ""
	}
	return m[1], strings.TrimSpace(input[len(m[0]):])
}

// Older workers wrap commands in a task prompt. Refuse the launch before it
// can reach one of those workers, including during a rolling upgrade.
func (c Command) commandError(supported bool) string {
	if c.OneShot == nil || c.TaskID != "" || c.Tool == "Synaxis" {
		return ""
	}
	name, arg := slash(c.Input)
	if name == "" && c.NextModel == nil && c.NextEffort == nil {
		return ""
	}
	if !supported {
		return "Update this client to use structured chat commands."
	}
	if name == "" {
		return ""
	}
	if c.hasMedia() {
		return "Send images separately from commands."
	}
	switch c.Tool {
	case "Codex":
		if !c.OneShot.Native {
			return "Codex commands require App Server."
		}
		if name == "rename" && arg == "" {
			return "Supply a name after /rename."
		}
		if name == "fork" && arg != "" && !threadID.MatchString(arg) {
			return "Choose a completed Codex turn to fork."
		}
		if name == "fork" && c.Parent == "" {
			return "Use /fork in an existing Codex conversation."
		}
	case "Hermes":
		if !c.OneShot.ACP {
			return "Hermes commands require ACP."
		}
	}
	return ""
}
