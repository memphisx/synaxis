package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// A sequence is meaningful only within a single worker instance. Never replay
// terminal input or a standalone prompt. Task instructions already live in
// the operator board. All accesses are under the history/hub mutex.
type outbox struct {
	Instance string
	Commands []Command
}

func durable(c Command) bool {
	return (c.Action == "capacity" && c.Capacity.valid()) || c.Action == "stop" || c.Action == "graceful-stop" || (c.Action == "start" && c.Open != "join" && (c.TaskID != "" || c.OneShot == nil))
}
func (h *history) loadOutbox(name string, raw []byte) error {
	var saved outbox
	if err := json.Unmarshal(raw, &saved); err != nil {
		return err
	}
	if len(saved.Commands) > 64 {
		return fmt.Errorf("oversized outbox for %s", name)
	}
	seq := 0
	for _, c := range saved.Commands {
		if c.Node != name || !durable(c) || c.Seq <= seq || saved.Instance == "" || !valid.MatchString(c.ID) {
			return fmt.Errorf("invalid outbox for %s", name)
		}
		seq = c.Seq
	}
	if h.outboxes == nil {
		h.outboxes = map[string]outbox{}
	}
	h.outboxes[name] = saved
	return nil
}
func (h *history) loadFileOutbox(name string) error {
	raw, err := os.ReadFile(filepath.Join(h.dir, ".outbox-"+name+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.loadOutbox(name, raw)
}
func (h *history) persistOutbox(name string, saved outbox) error {
	var err error
	if h.store != nil {
		err = h.store.save("outbox/"+name, saved)
	} else if h.dir != "" {
		err = saveJSON(filepath.Join(h.dir, ".outbox-"+name+".json"), saved)
	}
	if err != nil {
		return err
	}
	if h.outboxes == nil {
		h.outboxes = map[string]outbox{}
	}
	h.outboxes[name] = saved
	return nil
}
func (h *history) stage(instance string, c Command) error {
	if !durable(c) {
		return nil
	}
	// Whitelist persisted fields. A stop request needs only the target ID.
	record := Command{Action: c.Action, ID: c.ID, Node: c.Node, Seq: c.Seq}
	if c.Action == "capacity" {
		record.Capacity = c.Capacity
	}
	if c.Action == "start" {
		record.TimeoutMinutes = c.TimeoutMinutes
		record.Profile, record.Tool, record.WorkDir = c.Profile, c.Tool, c.WorkDir
		record.Limits, record.Watch, record.TaskID, record.OneShot = c.Limits, c.Watch, c.TaskID, c.OneShot
		if c.TaskID != "" {
			record.Input = c.Input
			record.BaseCommit = c.BaseCommit
		}
	}
	prior := h.outboxes[c.Node]
	next := outbox{Instance: instance}
	if prior.Instance == instance {
		next.Commands = slices.Clone(prior.Commands)
	}
	if len(next.Commands) >= 64 {
		return fmt.Errorf("outbox full")
	}
	next.Commands = append(next.Commands, record)
	return h.persistOutbox(c.Node, next)
}
func (h *history) restore(name string, r Report) *peer {
	p := &peer{instance: r.Instance, seq: r.Ack}
	if saved := h.outboxes[name]; saved.Instance == r.Instance {
		p.queue = slices.Clone(saved.Commands)
		for _, cmd := range p.queue {
			p.seq = max(p.seq, cmd.Seq)
		}
	}
	return p
}
func (h *history) acknowledge(name string, r Report) error {
	prior := h.outboxes[name]
	if len(prior.Commands) == 0 {
		return nil
	}
	if prior.Instance != r.Instance {
		return h.persistOutbox(name, outbox{})
	}
	n := 0
	for n < len(prior.Commands) && prior.Commands[n].Seq <= r.Ack {
		n++
	}
	if n == 0 {
		return nil
	}
	return h.persistOutbox(name, outbox{Instance: r.Instance, Commands: slices.Clone(prior.Commands[n:])})
}
