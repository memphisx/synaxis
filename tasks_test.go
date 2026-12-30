package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestTaskReview(t *testing.T) {
	dir := t.TempDir()
	admin := strings.Repeat("o", 24)
	keys := map[string]string{"alpha": strings.Repeat("a", 24), "beta": strings.Repeat("b", 24), "third": strings.Repeat("c", 24)}
	var mux *http.ServeMux
	load := func() {
		b, err := openBoard(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		mux = http.NewServeMux()
		b.register(mux, admin)
	}
	load()
	send := func(actor, key string, q taskRequest) *httptest.ResponseRecorder {
		path := "/tasks"
		if actor != "" {
			path += "/" + actor
		}
		data, _ := json.Marshal(q)
		req := httptest.NewRequest("POST", path, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	call := func(actor string, q taskRequest, want int) string {
		t.Helper()
		key := keys[actor]
		if actor == "" {
			key = admin
		}
		w := send(actor, key, q)
		if w.Code != want {
			t.Fatalf("%v %s: status %d", q, actor, w.Code)
		}
		return w.Body.String()
	}
	proposal := taskRequest{Action: "propose", To: "beta", Description: "review document"}
	if send("", keys["alpha"], proposal).Code != 401 || send("beta", keys["alpha"], proposal).Code != 401 {
		t.Fatal("key isolation")
	}
	var created task
	if err := json.Unmarshal([]byte(call("alpha", proposal, 200)), &created); err != nil {
		t.Fatal(err)
	}
	id := created.ID
	if created.Status != "pending" || id == "" {
		t.Fatal(created)
	}
	list := taskRequest{Action: "list"}
	if strings.Contains(call("beta", list, 200), id) {
		t.Fatal("unapproved task disclosed")
	}
	approve := taskRequest{Action: "approve", ID: id}
	call("alpha", approve, 409)
	call("beta", taskRequest{Action: "claim", ID: id}, 409)
	call("", approve, 200)
	load()
	if !strings.Contains(call("beta", list, 200), id) || strings.Contains(call("third", list, 200), id) {
		t.Fatal("wrong recipients")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 6 {
		wg.Go(func() {
			if send("beta", keys["beta"], taskRequest{Action: "claim", ID: id}).Code == 200 {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("non-exclusive claim", wins.Load())
	}
	finish := taskRequest{Action: "complete", ID: id, Result: "review finished"}
	call("alpha", finish, 409)
	call("beta", finish, 200)
	call("beta", finish, 409)
	load()
	if !strings.Contains(call("alpha", list, 200), finish.Result) {
		t.Fatal("lost result")
	}
}
