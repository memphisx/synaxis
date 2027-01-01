package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type rolloutItem struct {
	Name, Tag, Target string
	Previous          time.Time
	Started           time.Time
	Done              bool
}
type rollout struct {
	ID      string
	Limit   int
	Items   []rolloutItem
	Updated time.Time
	Message string
}

func (r *rollout) active() bool { return r != nil && r.Message == "" }
func (h *history) saveRollout(r rollout) error {
	if h.store != nil {
		raw, err := json.Marshal(r)
		if err != nil {
			return err
		}
		_, err = h.store.tx.Exec("INSERT INTO synaxis_rollout(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=EXCLUDED.payload", raw)
		if err != nil {
			h.store.err = err
			return err
		}
		h.store.changed = true
	} else if h.dir != "" {
		if err := saveJSON(filepath.Join(h.dir, "fleet-rollout.json.state"), r); err != nil {
			return err
		}
	}
	h.rollout = &r
	return nil
}
func (h *history) loadRollout() error {
	var raw []byte
	var err error
	if h.store != nil {
		err = h.store.tx.QueryRow("SELECT (SELECT payload FROM synaxis_rollout WHERE id=1)").Scan(&raw)
	} else {
		raw, err = os.ReadFile(filepath.Join(h.dir, "fleet-rollout.json.state"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	if err != nil || len(raw) == 0 {
		return err
	}
	return json.Unmarshal(raw, &h.rollout)
}
func (h *history) planRollout(c Command, peers map[string]*peer, now time.Time) error {
	if c.Action == "stop-rollout" {
		if !h.rollout.active() || h.rollout.ID != c.ID {
			return errors.New("rollout already changed")
		}
		r := *h.rollout
		r.Message = "Stopped dispatch. Updates already started can finish."
		return h.saveRollout(r)
	}
	if h.rollout.active() && now.Sub(h.rollout.Updated) < 30*time.Minute {
		return errors.New("a rollout is already running")
	}
	r := c.Batch
	if r == nil || r.Limit < 1 || r.Limit > 4 || len(r.Items) == 0 || len(r.Items) > 64 {
		return errors.New("select up to 64 clients and one to four concurrent updates")
	}
	next := rollout{ID: rand.Text(), Limit: r.Limit, Updated: now}
	seen := map[string]bool{}
	for _, item := range r.Items {
		p := peers[item.Name]
		if p == nil || seen[item.Name] || h.pairs.revoked(item.Name) || now.Sub(p.Seen) > 5*time.Second || !p.Update.accepts("install:"+item.Tag) || item.Target == "" || item.Target != p.Update.Target {
			return errors.New("client or release changed; review the selection")
		}
		seen[item.Name] = true
		next.Items = append(next.Items, rolloutItem{Name: item.Name, Tag: item.Tag, Target: item.Target})
	}
	return h.saveRollout(next)
}

// Each client report can dispatch only to its own connection. Concurrent
// replicas serialize slot reservations through the same rollout row.
func (h *history) advanceRollout(name string, p *peer, enqueue func(*peer, Command) error) error {
	if !h.rollout.active() {
		return nil
	}
	r := *h.rollout
	now := time.Now().UTC()
	running, done, first, index := 0, 0, -1, -1
	for i, item := range r.Items {
		if item.Name == name {
			index = i
		}
		if item.Done {
			done++
			continue
		}
		if !item.Started.IsZero() {
			running++
			if now.Sub(item.Started) > 30*time.Minute {
				r.Message = "Timed out waiting for " + item.Name
				return h.saveRollout(r)
			}
		} else if first < 0 {
			first = i
		}
	}
	if now.Sub(r.Updated) > 30*time.Minute {
		r.Message = "Timed out waiting for the next client."
		return h.saveRollout(r)
	}
	if index < 0 || r.Items[index].Done {
		return nil
	}
	item := r.Items[index]
	u := p.Update
	if u == nil || u.Pending || u.Draining || p.HarnessUpdate != nil && p.HarnessUpdate.Running {
		return nil
	}
	r.Updated = now
	if item.Started.IsZero() {
		if running >= r.Limit || index != first {
			return nil
		}
		if !u.accepts("install:"+item.Tag) || item.Target != u.Target || u.Problem != "" {
			r.Message = "Release or availability changed on " + name
			return h.saveRollout(r)
		}
		if len(p.queue) >= 64 {
			return nil
		}
		item.Started = now
		if len(u.History) > 0 {
			item.Previous = u.History[0].At
		}
	} else {
		if len(u.History) == 0 || u.History[0].At.Equal(item.Previous) {
			if u.Problem != "" {
				r.Message = "Update failed on " + name
				return h.saveRollout(r)
			}
			return nil
		}
		if u.History[0].Result != "successful" || p.ClientBuild != item.Target {
			r.Message = "Check the update history on " + name
			return h.saveRollout(r)
		}
		item.Done = true
		if done+1 == len(r.Items) {
			r.Message = "All selected clients updated and reconnected."
		}
	}
	r.Items = slices.Clone(r.Items)
	r.Items[index] = item
	if err := h.saveRollout(r); err != nil {
		return err
	}
	if !item.Done {
		return enqueue(p, Command{Node: name, ID: rand.Text(), Action: "update-client", Operation: "install:" + item.Tag})
	}
	return nil
}
