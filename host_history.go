package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Keep 25 UTC hour slots so the oldest partial hour survives a rolling day.
// Standalone writes replace only the current hour, never a whole day's data.
type metricHours map[int][]hostSample

func (h *history) metricPath(name string, slot int) string {
	return filepath.Join(h.dir, fmt.Sprintf(".metrics-%s-%02d.json", name, slot))
}
func (h *history) loadMetrics(name string) error {
	for slot := range 25 {
		raw, err := os.ReadFile(h.metricPath(name, slot))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var rows []hostSample
		if err = json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		h.hours(name)[slot] = rows
	}
	return nil
}
func (h *history) hours(name string) metricHours {
	if h.metrics == nil {
		h.metrics = map[string]metricHours{}
	}
	if h.metrics[name] == nil {
		h.metrics[name] = metricHours{}
	}
	return h.metrics[name]
}
func higher[T int | float64](a, b *T) *T {
	if a == nil || b != nil && *b > *a {
		return b
	}
	return a
}

// Bucket by receipt time. A skewed worker clock must not extend retention.
func (h *history) recordHost(name string, s hostSample, now time.Time) error {
	s.Stamp = now.UTC().Truncate(time.Minute)
	if h.store != nil {
		_, err := h.store.tx.Exec(`INSERT INTO synaxis_host_minutes(client,stamp,cpu,ram,gpu) VALUES($1,$2,$3,$4,$5)
  ON CONFLICT(client,stamp) DO UPDATE SET
   cpu=greatest(synaxis_host_minutes.cpu,excluded.cpu),
   ram=greatest(synaxis_host_minutes.ram,excluded.ram),
   gpu=greatest(synaxis_host_minutes.gpu,excluded.gpu)`, name, s.Stamp, s.CPU, s.RAM, s.GPU)
		if err != nil {
			h.store.err = err
		}
		return err
	}
	slot := int(s.Stamp.Unix() / 3600 % 25)
	hours := h.hours(name)
	rows := hours[slot]
	if n := len(rows); n > 0 {
		last := rows[n-1]
		if last.Stamp.Equal(s.Stamp) {
			s.CPU = higher(last.CPU, s.CPU)
			s.RAM = higher(last.RAM, s.RAM)
			s.GPU = higher(last.GPU, s.GPU)
			rows = rows[:n-1]
		} else if !last.Stamp.Truncate(time.Hour).Equal(s.Stamp.Truncate(time.Hour)) || last.Stamp.After(s.Stamp) {
			rows = nil
		}
	}
	hours[slot] = append(rows, s)
	if h.dir != "" {
		return saveJSON(h.metricPath(name, slot), hours[slot])
	}
	return nil
}

func (h *history) daily(name string, now time.Time) ([]hostSample, error) {
	start := now.UTC().Add(-24 * time.Hour).Truncate(time.Minute)
	out := []hostSample{}
	if h.store != nil {
		rows, err := h.store.tx.Query("SELECT stamp,cpu,ram,gpu FROM synaxis_host_minutes WHERE client=$1 AND stamp >= $2 AND stamp <= $3 ORDER BY stamp", name, start, now)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var s hostSample
			if err = rows.Scan(&s.Stamp, &s.CPU, &s.RAM, &s.GPU); err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, rows.Err()
	}
	for _, rows := range h.metrics[name] {
		for _, s := range rows {
			if !s.Stamp.Before(start) && !s.Stamp.After(now) {
				out = append(out, s)
			}
		}
	}
	slices.SortFunc(out, func(a, b hostSample) int { return a.Stamp.Compare(b.Stamp) })
	return out, nil
}

// Archived clients stay discoverable after the transient live frame expires.
func (h *history) metricIndex(now time.Time) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	start := now.Add(-24 * time.Hour).Truncate(time.Minute)
	if h.store != nil {
		rows, err := h.store.tx.Query("SELECT client,max(stamp) FROM synaxis_host_minutes WHERE stamp >= $1 GROUP BY client", start)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var last time.Time
			if err = rows.Scan(&name, &last); err != nil {
				return nil, err
			}
			out[name] = last
		}
		return out, rows.Err()
	}
	for name, hours := range h.metrics {
		for _, rows := range hours {
			if n := len(rows); n > 0 {
				last := rows[n-1].Stamp
				if !last.Before(start) && last.After(out[name]) {
					out[name] = last
				}
			}
		}
	}
	return out, nil
}

func (h *history) serveMetrics(w http.ResponseWriter, keys map[string]string, name string) {
	allowed := h.pairs.names(keys)
	now := time.Now().UTC()
	var data any
	var err error
	if name == "*" {
		h.mu.Lock()
		index, e := h.metricIndex(now)
		h.mu.Unlock()
		for n := range index {
			if allowed[n] == "" || h.pairs.revoked(n) {
				delete(index, n)
			}
		}
		data, err = index, e
	} else if valid.MatchString(name) && allowed[name] != "" && !h.pairs.revoked(name) {
		h.mu.Lock()
		data, err = h.daily(name, now)
		h.mu.Unlock()
	} else {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}
