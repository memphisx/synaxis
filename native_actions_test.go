//go:build !controlplane

package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestReviewedActions(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(text string) {
		if err := os.WriteFile("file.txt", []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first\n")
	turn := apiTurn{Config: apiProfile{EditFiles: []string{"file.txt"}, Tests: map[string][]string{"unit": {"/usr/bin/true"}}}}
	if _, err := os.Stat("/usr/bin/true"); err != nil {
		turn.Config.Tests["unit"] = []string{"/bin/true"}
	}
	if len(turn.Config.availableTools()) != 2 {
		t.Fatal("unexpected tools")
	}
	call := apiCall{ID: "fixture"}
	call.Function.Name = "edit_file"
	call.Function.Arguments = `{"name":"file.txt","before":"first","after":"second"}`
	approve := func(r io.Reader) bool {
		var req hookRequest
		return json.NewDecoder(r).Decode(&req) == nil && req.valid() && strings.Contains(string(req.Input), "second")
	}
	if _, _, err := turn.perform(call, func(io.Reader) bool { return false }); err == nil {
		t.Fatal("denied edit")
	}
	if _, _, err := turn.perform(call, func(r io.Reader) bool { write("concurrent"); return approve(r) }); err == nil {
		t.Fatal("overwrote concurrent edit")
	}
	if b, _ := os.ReadFile("file.txt"); string(b) != "concurrent" {
		t.Fatal(string(b))
	}
	write("first\n")
	if _, _, err := turn.perform(call, approve); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("file.txt"); string(b) != "second\n" {
		t.Fatal(string(b))
	}
	call.Function.Name = "run_test"
	for _, args := range []string{`{"name":"unit","args":["other"]}`, `{"name":"missing"}`} {
		call.Function.Arguments = args
		if _, _, err := turn.perform(call, func(io.Reader) bool { t.Fatal("offered an invalid action"); return true }); err == nil {
			t.Fatal(args)
		}
	}
	call.Function.Arguments = `{"name":"unit"}`
	if _, _, err := turn.perform(call, func(io.Reader) bool { return false }); err == nil {
		t.Fatal("denied test")
	}
	result, _, err := turn.perform(call, func(io.Reader) bool { return true })
	if result != "passed" || err != nil {
		t.Fatal(result, err)
	}
}
