package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

func testImage(t *testing.T) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
func TestChatImage(t *testing.T) {
	valid := Command{Action: "start", Tool: "Codex", OneShot: &runOptions{Native: true}, Image: testImage(t)}
	check := func(c Command, upload, want bool) {
		t.Helper()
		raw, _ := json.Marshal(c)
		r := httptest.NewRequest("POST", "/api", bytes.NewReader(raw))
		if upload {
			r.Header.Set("X-Synaxis-Image", "1")
		}
		var got Command
		if decodeCommand(httptest.NewRecorder(), r, &got) != want {
			t.Fatal("unexpected upload validation")
		}
	}
	check(valid, true, true)
	check(valid, false, false)
	for _, modify := range []func(*Command){
		func(c *Command) { c.Tool = "Hermes" },
		func(c *Command) { c.OneShot = nil },
		func(c *Command) { c.TaskID = "a" },
		func(c *Command) { c.Action = "input" },
		func(c *Command) { c.Input = strings.Repeat("a", 16385) },
		func(c *Command) { c.Image = strings.Replace(c.Image, "png", "jpeg", 1) },
		func(c *Command) { c.Image = "https://example.org" },
		func(c *Command) { c.Image += "invalid" },
	} {
		bad := valid
		modify(&bad)
		check(bad, true, false)
	}
}

func TestFollowUpImage(t *testing.T) {
	c := Command{Action: "start", Parent: "a", Image: testImage(t), Input: "Describe"}
	s := Session{Tool: "Codex", ID: "a", Status: "exited", CanContinue: true, OneShot: &runOptions{Native: true}}
	next, ok := s.followUp(c)
	if !ok || next.Image != c.Image || !next.validImage() {
		t.Fatal("lost image")
	}
	s.OneShot.Native = false
	if _, ok := s.followUp(c); ok {
		t.Fatal("forwarded to incompatible CLI")
	}
}
