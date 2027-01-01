package main

import (
	"testing"
	"time"
)

func TestServerRollout(t *testing.T) {
	dir := t.TempDir()
	h, err := openHistory(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	peers := map[string]*peer{}
	plan := &rollout{Limit: 1}
	for _, name := range []string{"a", "b"} {
		peers[name] = &peer{Node: Node{Name: name, Seen: now, Update: &updateStatus{Policy: "managed", Target: "rev", Available: "v1.2.3"}}}
		plan.Items = append(plan.Items, rolloutItem{Name: name, Tag: "v1.2.3", Target: "rev"})
	}
	if err = h.planRollout(Command{Action: "start-rollout", Batch: plan}, peers, now); err != nil {
		t.Fatal(err)
	}
	var sent []string
	advance := func(name string) {
		err := h.advanceRollout(name, peers[name], func(_ *peer, c Command) error { sent = append(sent, c.Node); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	advance("a")
	h, err = openHistory(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	advance("b")
	if len(sent) != 1 || sent[0] != "a" {
		t.Fatal(sent)
	}
	peers["a"].ClientBuild = "rev"
	peers["a"].Update.History = []updateEvent{{At: now, Result: "successful"}}
	advance("a")
	advance("b")
	if len(sent) != 2 || sent[1] != "b" {
		t.Fatal(sent)
	}
	peers["b"].Update.Problem = "failed"
	advance("b")
	if h.rollout.active() {
		t.Fatal("continued after failure")
	}
}
