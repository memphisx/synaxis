package main

import (
	"slices"
	"testing"
	"time"
)

func TestPressure(t *testing.T) {
	limits := &hostLimits{CPU: 90, GPU: 95, RAM: 99}
	now := time.Now()
	cpu, gpu := 90.0, 98
	var rows []hostSample
	for i := range 3 {
		rows = append(rows, hostSample{Stamp: now.Add(time.Duration(i) * 10 * time.Second), CPU: &cpu, GPU: &gpu})
		if _, raised := pressure(rows, limits, nil); i < 2 && len(raised) > 0 {
			t.Fatal("premature")
		}
	}
	active, raised := pressure(rows, limits, nil)
	if !slices.Equal(raised, []string{"CPU", "GPU"}) {
		t.Fatal(raised)
	}
	if _, dup := pressure(rows, limits, active); len(dup) > 0 {
		t.Fatal("duplicate")
	}
	rows[1].GPU = nil
	if _, raised := pressure(rows, limits, nil); len(raised) != 1 {
		t.Fatal("missing sensor")
	}
	cpu = 20
	if active, _ := pressure(rows, limits, active); !slices.Equal(active, []string{"GPU"}) {
		t.Fatal(active)
	}
	cpu = 100
	rows[2].Stamp = now.Add(time.Minute)
	if _, raised := pressure(rows, limits, nil); len(raised) > 0 {
		t.Fatal("stale")
	}
	limits.CPU = 101
	if (&launchPolicy{Warnings: limits, Limit: 1}).valid() {
		t.Fatal("invalid threshold")
	}
}
