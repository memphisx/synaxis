package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDailyHistory(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"desk": strings.Repeat("a", 24)}
	h, err := openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	for _, minutes := range []int{1501, 1441, 1440, 1439, 0} {
		for _, v := range []int{20, 99, 0} {
			cpu := float64(v)
			if err = h.recordHost("desk", hostSample{CPU: &cpu, GPU: &v}, now.Add(-time.Duration(minutes)*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
	}
	h, err = openHistory(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := h.daily("desk", now)
	if err != nil || len(rows) != 3 || !rows[0].Stamp.Equal(now.Add(-24*time.Hour)) || *rows[2].CPU != 99 || *rows[2].GPU != 99 || rows[2].RAM != nil {
		t.Fatal(rows, err)
	}
	idx, err := h.metricIndex(now.Add(25 * time.Hour))
	if err != nil || len(idx) > 0 {
		t.Fatal(idx, err)
	}
	admin := strings.Repeat("b", 24)
	handler := hubWithHistory(admin, keys, h)
	for _, tc := range []struct {
		name, auth string
		status     int
	}{{"desk", "", 401}, {"unknown", admin, 404}, {"desk", admin, 200}, {"*", admin, 200}} {
		r := httptest.NewRequest("GET", "/history?metrics="+tc.name, nil)
		r.Header.Set("Authorization", "Bearer "+tc.auth)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc, w.Code)
		}
	}
}
