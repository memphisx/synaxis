package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

type hostLimits struct{ CPU, RAM, GPU int }

func (l *hostLimits) valid() bool {
	return l == nil || l.CPU >= 0 && l.CPU <= 100 && l.RAM >= 0 && l.RAM <= 100 && l.GPU >= 0 && l.GPU <= 100
}

// Only distinct, consecutive host readings count. Missing measurements are
// unknown, never zero. Require three normal readings to rearm a warning.
func pressure(rows []hostSample, limits *hostLimits, active []string) (warnings, raised []string) {
	if limits == nil || !limits.valid() {
		return
	}
	if len(rows) > 3 {
		rows = rows[len(rows)-3:]
	}
	for i, key := range []string{"CPU", "RAM", "GPU"} {
		limit := [...]int{limits.CPU, limits.RAM, limits.GPU}[i]
		if limit == 0 {
			continue
		}
		high, low := 0, 0
		for j, r := range rows {
			if j > 0 && (r.Stamp.Sub(rows[j-1].Stamp) > 20*time.Second || !r.Stamp.After(rows[j-1].Stamp)) {
				high, low = 0, 0
			}
			var v float64
			switch key {
			case "CPU":
				if r.CPU == nil {
					continue
				}
				v = *r.CPU
			case "RAM":
				if r.RAM == nil {
					continue
				}
				v = *r.RAM
			case "GPU":
				if r.GPU == nil {
					continue
				}
				v = float64(*r.GPU)
			}
			if v >= float64(limit) {
				high++
			} else {
				low++
			}
		}
		was := slices.Contains(active, key)
		if high == 3 || was && low != 3 {
			warnings = append(warnings, key)
		}
		if high == 3 && !was {
			raised = append(raised, key)
		}
	}
	return
}

type pressureEvent struct{ name, metrics string }

func (s *alertSender) notifyPressure(event *pressureEvent) {
	if s == nil || event == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		for attempt := 0; attempt < 3; attempt++ {
			ok, retry := s.post(ctx, fmt.Sprintf("Sustained high %s on %s.", event.metrics, event.name), map[string]string{"event": "host.pressure", "client": event.name, "metrics": event.metrics})
			if ok {
				return
			}
			if !retry || ctx.Err() != nil {
				break
			}
			if attempt < 2 {
				time.Sleep(time.Second * time.Duration(2<<attempt))
			}
		}
		log.Printf("Host warning delivery failed for %s", event.name)
	}()
}

func (h *history) samplePressure(name string, p *peer, n *Node) {
	n.HostWarnings = nil
	if !n.CanWarnHost || n.Capacity == nil {
		return
	}
	var raised []string
	n.HostWarnings, raised = pressure(p.recent, n.Capacity.Warnings, p.HostWarnings)
	if len(raised) == 0 || !h.enabled {
		return
	}
	event := &pressureEvent{name, strings.Join(raised, ", ")}
	if h.store != nil {
		h.store.pressure = event
	} else {
		h.sender.notifyPressure(event)
	}
}
