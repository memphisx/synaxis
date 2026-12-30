//go:build !controlplane

package main

import (
	"bytes"
	"testing"
	"time"
)

func TestTerminal(t *testing.T) {
	a := agent{root: t.TempDir()}
	c := Command{Action: "start", Tool: "Shell", Profile: "work", ID: "demo"}
	a.apply(c)
	if len(a.jobs) != 0 {
		t.Fatal("shell enabled")
	}
	a.tools = []string{"Shell"}
	a.apply(c)
	a.apply(Command{ID: c.ID, Action: "input", Input: "echo $HOME; exit\r"})
	for i := 0; i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		a.Lock()
		p := a.jobs[0]
		if p.Status != "running" {
			defer a.Unlock()
			if p.Status != "exited" || !bytes.Contains(p.Output, []byte(a.root+"/Shell/work")) {
				t.Fatalf("%s %q", p.Status, p.Output)
			}
			return
		}
		a.Unlock()
	}
	a.apply(Command{ID: c.ID, Action: "stop"})
	t.Fatal("terminal timeout")
}
