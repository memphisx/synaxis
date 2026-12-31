//go:build !controlplane

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestClaudeImageTurn(t *testing.T) {
	opt, ok := parseOptions("Claude Code", "--input-format <format>\n  text or stream-json")
	if !ok || !opt.ImageStream {
		t.Fatal("image input not detected")
	}
	c := Command{Action: "start", Tool: "Claude Code", OneShot: &runOptions{}, Image: testImage(t), Input: "Describe this image"}
	if !c.validImage() {
		t.Fatal("valid image rejected")
	}
	for _, id := range []string{"", "01912345-aaaa-4444-bbbb-123456789012"} {
		args, err := clientArgs(c, id, false, "")
		line := strings.Join(args, " ")
		if err != nil || !strings.Contains(line, "--input-format stream-json") || strings.Contains(line, c.Image) || strings.Contains(line, c.Input) || !strings.Contains(line, id) {
			t.Fatal("incorrect arguments", err)
		}
	}
	var event struct {
		Type    string
		Message struct {
			Role    string
			Content []struct {
				Text   string
				Source struct{ Data string }
			}
		}
	}
	raw := claudeImageTurn(c)
	if json.Unmarshal([]byte(raw), &event) != nil || event.Type != "user" || event.Message.Role != "user" || len(event.Message.Content) != 2 || !strings.HasSuffix(event.Message.Content[1].Text, c.Input) || "data:image/png;base64,"+event.Message.Content[0].Source.Data != c.Image {
		t.Fatal("invalid message")
	}
	s := Session{Tool: c.Tool, ID: "a", Status: "exited", CanContinue: true, OneShot: c.OneShot}
	c.Parent = "a"
	next, ok := s.followUp(c)
	if !ok || next.Image != c.Image {
		t.Fatal("missing continuation image")
	}
}
