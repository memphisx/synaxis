package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLimitNegotiation(t *testing.T) {
	admin, key := strings.Repeat("a", 24), strings.Repeat("k", 24)
	h := hub(admin, map[string]string{"lab": key})
	request := func(path, token string, v any, want int) {
		t.Helper()
		data, _ := json.Marshal(v)
		r := httptest.NewRequest("POST", path, strings.NewReader(string(data)))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%+v got %d want %d", v, w.Code, want)
		}
	}
	cmd := Command{Node: "lab", Action: "start", Tool: "Shell", Profile: "test"}
	for _, mode := range []string{"", "watchdog", "cgroup"} {
		request("/sync/lab", key, Report{Node: Node{LimitMode: mode}, Instance: "one"}, 200)
		for _, limits := range []Limits{{}, {Mode: "watchdog", CPUPercent: 50}, {Mode: "cgroup", MemoryMiB: 128}, {CPUPercent: 1}, {Mode: mode, MemoryMiB: -1}, {Mode: mode, CPUPercent: 102401}, {Mode: mode, MemoryMiB: 16777217}} {
			cmd.Limits = limits
			want := 409
			if limits == (Limits{}) || limits.Mode == mode && (limits.CPUPercent == 50 || limits.MemoryMiB == 128) {
				want = 200
			}
			request("/api", admin, cmd, want)
		}
	}
}
