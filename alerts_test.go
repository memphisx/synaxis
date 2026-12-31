package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAlertDelivery(t *testing.T) {
	dir := t.TempDir()
	keys := map[string]string{"lab": strings.Repeat("k", 24)}
	open := func() *history {
		h, err := openHistory(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		h.enabled = true
		return h
	}
	h := open()
	now := time.Now().UTC()
	s := &Session{ID: "demo", Tool: "Shell", Profile: "sensitive", Output: []byte("transcript"), Status: "running"}
	if err := h.observe("lab", []*Session{s}, now); err != nil {
		t.Fatal(err)
	}
	if err := h.watch("lab", s.ID, true); err != nil {
		t.Fatal(err)
	}
	h = open()
	s.Status = "exited"
	if err := h.observe("lab", []*Session{s}, now); err != nil {
		t.Fatal(err)
	}
	h = open()
	var requests atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.FormValue("token") != "token" || r.FormValue("user") != "user" || r.FormValue("message") != "Shell demo on lab exited." {
			t.Error("unexpected notification payload")
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `{"status":1}`)
	}))
	defer mock.Close()
	p := newPushover("token", "user")
	p.endpoint = mock.URL
	h.deliverOne(context.Background(), p, now)
	h = open()
	h.deliverOne(context.Background(), p, now)
	if requests.Load() != 1 {
		t.Fatal("retried too early")
	}
	h.deliverOne(context.Background(), p, now.Add(time.Minute))
	h = open()
	if err := h.observe("lab", []*Session{s}, now); err != nil {
		t.Fatal(err)
	}
	h.deliverOne(context.Background(), p, now.Add(time.Hour))
	row := h.rows["lab"][0]
	if row.AlertLog == nil || len(*row.AlertLog) != 2 {
		t.Fatal("missing persisted delivery log")
	}
	first, last := (*row.AlertLog)[0], (*row.AlertLog)[1]
	if first.Number != 1 || first.Outcome != "retry" || first.At.IsZero() || last.Number != 2 || last.Outcome != "sent" || last.At.Before(first.At) || row.RetryAt != nil {
		t.Fatalf("unexpected delivery log: %+v", *row.AlertLog)
	}
	if requests.Load() != 2 || h.rows["lab"][0].Alert != "sent" {
		t.Fatal("delivery was lost or repeated")
	}
}

func TestWatchOnStart(t *testing.T) {
	admin, key := strings.Repeat("a", 24), strings.Repeat("b", 24)
	keys := map[string]string{"lab": key}
	h, _ := openHistory("", keys)
	handler := hubWithHistory(admin, keys, h)
	post := func(path, token string, data any, want int) string {
		t.Helper()
		b, _ := json.Marshal(data)
		r := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	rep := Report{Instance: "one"}
	post("/sync/lab", key, rep, 200)
	cmd := Command{Node: "lab", Action: "start", Tool: "Codex", Profile: "work", Watch: true}
	post("/api", admin, cmd, 409)
	h.enabled = true
	id := post("/api", admin, cmd, 200)
	rep.Ack = 1
	rep.Sessions = []*Session{{ID: id, Tool: "Codex", Status: "failed"}}
	post("/sync/lab", key, rep, 200)
	if h.rows["lab"][0].Alert != "pending" {
		t.Fatal("missed immediate exit")
	}
	cmd = Command{Node: "lab", ID: id, Action: "watch", Watch: false}
	post("/api", key, cmd, 401)
	post("/api", admin, cmd, 409)
}

func TestCancelAndInterrupt(t *testing.T) {
	h, _ := openHistory("", nil)
	now := time.Now()
	if err := h.observe("lab", []*Session{{ID: "one", Status: "running"}, {ID: "two", Status: "running"}}, now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "two"} {
		if err := h.watch("lab", id, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.watch("lab", "two", false); err != nil {
		t.Fatal(err)
	}
	if err := h.observe("lab", nil, now); err != nil {
		t.Fatal(err)
	}
	if h.rows["lab"][0].Alert != "" || h.rows["lab"][1].Alert != "pending" {
		t.Fatal(h.rows)
	}
}

func TestDeliveryFailureLimits(t *testing.T) {
	for _, tc := range []struct{ code, attempts int }{{400, 1}, {500, 3}} {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			h, _ := openHistory("", nil)
			h.rows["lab"] = []record{{ID: "example", Alert: "pending"}}
			var requests atomic.Int32
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(tc.code) }))
			defer mock.Close()
			p := newPushover("token", "user")
			p.endpoint = mock.URL
			for i := 0; i < 6; i++ {
				h.deliverOne(context.Background(), p, time.Now().Add(time.Duration(i)*time.Minute))
			}
			entries := h.rows["lab"][0].AlertLog
			if entries == nil || len(*entries) != tc.attempts || (*entries)[tc.attempts-1].Outcome != "failed" {
				t.Fatal("incorrect failure history")
			}
			if int(requests.Load()) != tc.attempts || h.rows["lab"][0].Alert != "failed" {
				t.Fatalf("requests %d rows %v", requests.Load(), h.rows)
			}
		})
	}
}

func TestExitWebhook(t *testing.T) {
	for _, u := range []string{"http://example.com", "https://user:pass@example.com", "https:///x", "https://host/#abc"} {
		if _, err := exitSender("", "", u); err == nil {
			t.Fatal("invalid URL accepted")
		}
	}
	if _, err := exitSender("token", "user", "https://example.com"); err == nil {
		t.Fatal("ambiguous routing")
	}
	for _, code := range []int{204, 307, 400, 429, 500} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var msg map[string]string
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&msg) != nil || len(msg) != 5 || msg["client"] != "desk" || msg["session"] != "abc" || msg["outcome"] != "stopped with an error" || msg["tool"] != "Session" || msg["event"] != "session.exit" {
				t.Error("unexpected webhook payload")
			}
			w.WriteHeader(code)
		}))
		p, err := exitSender("", "", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		p.client.Transport = srv.Client().Transport
		ok, retry := p.send(context.Background(), "desk", record{ID: "abc", Tool: "private", Status: "private error"})
		srv.Close()
		if ok != (code == 204) || retry != (code == 429 || code == 500) {
			t.Fatal(code, ok, retry)
		}
	}
}

func TestBudgetNotification(t *testing.T) {
	dir := t.TempDir()
	b, err := openBoard(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	cost := 7.0
	h := &history{rows: map[string][]record{"desk": {{ID: "run", Usage: &runUsage{EstimatedUSD: &cost}}}}}
	b.history = h
	input := project{Name: "Private", Goal: "private goal", NotifyBudget: true, BudgetUSD: 10}
	if _, err = b.saveProject(input); err == nil {
		t.Fatal("no channel")
	}
	h.enabled = true
	p, err := b.saveProject(input)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.commit([]task{{ID: "test", To: "desk", SessionID: "run", Workflow: &factoryStage{ProjectID: p.ID}}}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event map[string]string
		n := calls.Add(1)
		if json.NewDecoder(r.Body).Decode(&event) != nil || len(event) != 3 || event["event"] != "project.budget" || event["project"] != p.ID[len(p.ID)-8:] || event["threshold"] != map[int32]string{1: "80", 2: "80", 3: "100"}[n] {
			t.Error(event)
		}
		if n == 1 {
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	sender := &alertSender{endpoint: srv.URL, client: srv.Client()}
	now := time.Now().UTC()
	check := func(want int32) {
		t.Helper()
		if err := deliverBudget(t.Context(), sender, func(_ context.Context, fn func(*board) error) error { return fn(b) }, now); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != want {
			t.Fatalf("got %d notifications, want %d", calls.Load(), want)
		}
	}
	check(0)
	cost = 8
	check(1)
	check(1)
	now = now.Add(time.Minute)
	check(2)
	b, err = openBoard(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.history = h
	p.Name = "Edited"
	p.BudgetAlert = &budgetAlert{Level: 100, Status: "sent"}
	p, err = b.saveProject(p)
	if err != nil || p.BudgetAlert.Level != 80 || p.BudgetAlert.Status != "sent" {
		t.Fatal(p, err)
	}
	check(2)
	cost = 10
	check(3)
	check(3)
	p.BudgetUSD = 20
	p, err = b.saveProject(p)
	if err != nil || p.BudgetAlert != nil {
		t.Fatal(p, err)
	}
	check(3)
}

func TestNotificationRoutes(t *testing.T) {
	var count atomic.Int32
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		switch r.URL.Path {
		case "/default":
			if r.FormValue("priority") != "-1" || r.FormValue("token") != "fixture" {
				t.Error("wrong default priority or channel")
			}
			fmt.Fprint(w, `{"status":1}`)
		case "/pressure", "/budget":
			var data map[string]string
			if json.NewDecoder(r.Body).Decode(&data) != nil || len(data) != 2 || data["priority"] != map[string]string{"/pressure": "high", "/budget": "normal"}[r.URL.Path] || data["event"] != map[string]string{"/pressure": "host.pressure", "/budget": "project.budget"}[r.URL.Path] {
				t.Error("unexpected webhook body")
			}
		default:
			t.Error("unknown endpoint")
		}
	}))
	defer mock.Close()
	p := newPushover("fixture", "user")
	p.client = mock.Client()
	p.endpoint = mock.URL + "/default"
	if err := p.configure(mock.URL+"/budget", mock.URL+"/pressure", "project.budget=normal,host.pressure=high,session.exit=low"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"project.budget", "host.pressure", "session.exit"} {
		if ok, retry := p.post(context.Background(), "private", map[string]string{"event": kind}); !ok || retry {
			t.Fatal(kind)
		}
	}
	if count.Load() != 3 {
		t.Fatal("wrong delivery count")
	}
	for _, bad := range []string{"host.pressure=high,host.pressure=low", "host.pressure=2", "unknown=normal"} {
		if p.configure("", "", bad) == nil {
			t.Fatal(bad)
		}
	}
	if p.configure("http://example.org", "", "") == nil || (*alertSender)(nil).configure(mock.URL, "", "") == nil {
		t.Fatal("accepted unavailable route")
	}
}

func TestTextAlerts(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/override" {
			if r.Header.Get("Content-Type") != "application/json" || !strings.Contains(string(data), "project.budget") {
				t.Error("override")
			}
		} else if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") || strings.Contains(string(data), "private") || !strings.HasPrefix(string(data), "[high] Synaxis") {
			t.Error("text alert")
		}
		w.WriteHeader(202)
	}))
	defer server.Close()
	sender, err := defaultText(server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	sender.client = server.Client()
	if err := sender.configure(server.URL+"/override", "", "session.exit=high,host.pressure=high"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"session.exit", "host.pressure", "project.budget", "unknown"} {
		if ok, retry := sender.post(t.Context(), "private", map[string]string{"event": kind, "client": "private"}); ok != (kind != "unknown") || retry {
			t.Fatal(kind)
		}
	}
	if _, err := defaultText(server.URL, sender); err == nil {
		t.Fatal("multiple channels")
	}
	if _, err := defaultText("http://example.org", nil); err == nil {
		t.Fatal("http accepted")
	}
}
