package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestWorkflowHook(t *testing.T) {
	key := strings.Repeat("x", 32)
	clients := map[string]string{"desk": "fixture"}
	config := `{"nightly":{"Key":"` + key + `","Stages":[{"To":"desk","Number":1,"Description":"Check"},{"To":"desk","Number":2,"Description":"Review"}]}}`
	for _, bad := range []string{strings.Replace(config, "desk", "unknown", 1), strings.Replace(config, key, "short", 1), strings.Replace(config, "Number", "bad", 1), config + config} {
		if _, err := parseHooks(bad, map[string]bool{}, clients); err == nil {
			t.Fatal("bad config")
		}
	}
	if _, err := parseHooks(config, map[string]bool{key: true}, clients); err == nil {
		t.Fatal("shared key")
	}
	hooks, err := parseHooks(config, map[string]bool{}, clients)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	b, _ := openBoard(dir, clients)
	handler := withHooks(http.NotFoundHandler(), hooks, func(_ context.Context, fn func(*board) error) error { return fn(b) })
	post := func(token, body string, status int) string {
		r := httptest.NewRequest("POST", "/hooks/nightly", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || strings.Contains(w.Body.String(), key) {
			t.Errorf("unexpected response %d", w.Code)
		}
		return w.Body.String()
	}
	const event = `{"Event":"build_4"}`
	post("wrong", event, 401)
	post(key, `{"Event":"build","Stages":[]}`, 400)
	post(key, `{"Event":"bad/id"}`, 400)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { post(key, event, 200) })
	}
	wg.Wait()
	if len(b.tasks) != 2 || b.tasks[0].Status != "pending" || b.tasks[1].Status != "blocked" {
		t.Fatal(b.tasks)
	}
	id := b.tasks[0].Workflow.ID
	b, err = openBoard(dir, clients)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post(key, event, 200), id) {
		t.Fatal("duplicate")
	}
	post(key, `{"Event":"build_5"}`, 409)
	for i := range b.tasks {
		b.tasks[i].Status = "cancelled"
	}
	post(key, `{"Event":"build_5"}`, 200)
}
