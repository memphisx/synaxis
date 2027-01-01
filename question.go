package main

import (
	"encoding/json"
	"slices"
	"strings"
)

func (q *permissionRequest) accepts(answer string) bool {
	if answer == "deny" {
		return true
	}
	if !q.Question {
		return answer == "allow"
	}
	if len(answer) > 4096 {
		return false
	}
	if q.Multiple {
		var chosen []string
		if json.Unmarshal([]byte(answer), &chosen) != nil || len(chosen) == 0 || len(chosen) > len(q.Choices) {
			return false
		}
		for _, v := range chosen {
			if !slices.Contains(q.Choices, v) {
				return false
			}
		}
		return true
	}
	var value string
	return json.Unmarshal([]byte(answer), &value) == nil && strings.TrimSpace(value) != "" && (len(q.Choices) == 0 || slices.Contains(q.Choices, value))
}
