package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestQuietIntervals(t *testing.T) {
	t0 := time.Now()
	s := &Session{ID: "one", Status: "running", Output: make([]byte, 32768), RSS: 2048}
	var o observation
	cfg := activitySettings{IdleSeconds: 10, SummarySeconds: 10}
	sample := func(second int) *activitySummary { return o.sample(s, cfg, t0.Add(time.Duration(second)*time.Second)) }
	for i := 0; i < 10; i += 2 {
		if sample(i) != nil || o.needsAttention(10) {
			t.Fatal("premature alert")
		}
	}
	s.CPU = 75
	if r := sample(10); r == nil || r.Bytes != 0 || r.PeakCPU != 75 || !o.needsAttention(10) {
		t.Fatal("missing quiet interval", r)
	}
	o.acknowledged = true
	sample(12)
	if o.needsAttention(10) {
		t.Fatal("duplicate attention request")
	}
	s.Offset += 42
	for i := 14; i < 20; i += 2 {
		sample(i)
	}
	if r := sample(20); r == nil || r.Bytes != 42 || r.PeakRSS != 2048 || o.needsAttention(10) {
		t.Fatal("buffer rollover", r)
	}
	sample(24)
	if !o.needsAttention(10) {
		t.Fatal("expected new request")
	}
	if sample(60) != nil || o.needsAttention(10) {
		t.Fatal("offline time counted")
	}
}

func TestActivityRetentionAndRestart(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"lab": "key"}
	h, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s := &Session{ID: "job", Status: "running", Output: []byte("sensitive terminal data")}
	p := &peer{Node: Node{Name: "lab", Sessions: []*Session{s}}}
	if err := h.observe("lab", p.Sessions, now); err != nil {
		t.Fatal(err)
	}
	cmd := Command{ID: s.ID, Activity: activitySettings{IdleSeconds: 9}}
	if h.configureActivity(p, cmd, now) == nil {
		t.Fatal("accepted short interval")
	}
	cmd.Activity = activitySettings{IdleSeconds: 10, SummarySeconds: 10}
	if err := h.configureActivity(p, cmd, now); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 70; i++ {
		now = now.Add(2 * time.Second)
		s.Offset += 1
		if err := h.sampleActivity(p, now); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(h.path("lab"))
	if err != nil || strings.Contains(string(data), "Output") || strings.Contains(string(data), "sensitive") {
		t.Fatal(err)
	}
	h, err = openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	a := h.rows["lab"][0].Activity
	if a.IdleSeconds != 10 || len(a.Summaries) != 12 || a.Summaries[0].Bytes != 5 || !a.Summaries[0].End.Equal(now) {
		t.Fatal(a)
	}
	s.Status = "exited"
	if err := h.observe("lab", p.Sessions, now); err != nil {
		t.Fatal(err)
	}
	if err := h.sampleActivity(p, now); err != nil {
		t.Fatal(err)
	}
	if len(p.observations) != 0 || h.rows["lab"][0].Activity != a {
		t.Fatal("bad exit cleanup")
	}
}

func TestQuietCPUThreshold(t *testing.T) {
	cfg := activitySettings{IdleSeconds: 10, BusyCPU: 10}
	if !cfg.valid() || (activitySettings{BusyCPU: 1}).valid() || (activitySettings{IdleSeconds: 10, BusyCPU: 101}).valid() {
		t.Fatal("invalid threshold handling")
	}
	var o observation
	start := time.Now()
	for i := 0; i <= 20; i++ {
		s := Session{CPU: 1}
		if i == 10 {
			s.CPU = 10
		}
		o.sample(&s, cfg, start.Add(time.Duration(i)*time.Second))
		if o.needsAttention(cfg.IdleSeconds) != (i == 20) {
			t.Fatal(i)
		}
	}
}
