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

func TestQuietInputHint(t *testing.T) {
	s := &Session{ID: "one", Tool: "Codex", Status: "running"}
	sessions := []*Session{s}
	for text, want := range map[string]bool{
		"Approve? [Y/n]\x1b[0m ": true, "Press enter to continue…": false, "Press Enter to continue": true, "Proceed?\nReading files": false, "Writing files": false, "Continue?": true, "secret [yes/no]: ": true, "yes": false,
	} {
		s.Output = []byte(text)
		if inputHint(sessions, s.ID) != want {
			t.Errorf("unexpected hint for %q", text)
		}
	}
	s.Output = []byte("private [y/n]")
	w := supervision{OnQuiet: true, Session: "one"}
	now := time.Now()
	o := &observation{last: now, quietSince: now.Add(-12 * time.Second)}
	p := &peer{Node: Node{Sessions: sessions}, observations: map[string]*observation{"one": o}}
	rows := []record{{ID: "one", Activity: &activity{activitySettings: activitySettings{IdleSeconds: 10}}}}
	if got := w.attention(p, rows); !strings.Contains(got, "confirmation") || strings.Contains(got, "private") {
		t.Fatal(got)
	}
	o.acknowledged = true
	if w.attention(p, rows) != "" {
		t.Fatal("acknowledged alert resurfaced")
	}
	s.OneShot = &runOptions{}
	if inputHint(sessions, s.ID) {
		t.Fatal("structured chat mistaken for prompt")
	}
}
