//go:build !controlplane

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHermesContinuation(t *testing.T) {
	const id = "20261009_151234_abcdef12"
	var r usageReader
	r.read("Hermes", []byte(`{"type":"result","exit_code":0,"session_id":"`+id+`","tokens":{"input":12,"output":3,"cache_read":4,"cache_write":5}}`), true)
	if !r.hermesSuccess || r.thread != id || *r.totals.Input != 12 || *r.totals.Output != 3 || *r.totals.Cached != 4 || *r.totals.CacheWrite != 5 {
		t.Fatal(r)
	}
	c := Command{Tool: "Hermes", Input: "hello", OneShot: &runOptions{}}
	args, err := clientArgs(c, id, true, "/tmp/test")
	if err != nil || strings.Join(args, " ") != "chat --oneshot --format stream-json --resume "+id+" --usage-file /tmp/test/usage.json --query Task:\nhello" {
		t.Fatal(args, err)
	}
	for _, bad := range []string{"latest", "--help", "/etc", "bad title"} {
		if _, err := clientArgs(c, bad, true, ""); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := clientArgs(c, id, false, ""); err == nil {
		t.Fatal("legacy CLI cannot resume")
	}
	var failed usageReader
	failed.read("Hermes", []byte(`{"type":"result","exit_code":1,"session_id":"`+id+`"}`), true)
	if failed.hermesSuccess || failed.thread != "" {
		t.Fatal(failed)
	}
}
func TestHermesCost(t *testing.T) {
	dir := t.TempDir()
	if hermesCost(dir) != nil {
		t.Fatal("missing report")
	}
	for _, input := range []string{`{"estimated_cost_usd":null}`, `{"estimated_cost_usd":-1}`, `{}`, `bad`, `{"estimated_cost_usd":0}`} {
		if err := os.WriteFile(filepath.Join(dir, "usage.json"), []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		n := hermesCost(dir)
		if (n != nil) != strings.Contains(input, ":0") {
			t.Fatal(input, n)
		}
	}
}
