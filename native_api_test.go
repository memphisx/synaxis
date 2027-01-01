//go:build !controlplane

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeAPIProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		`{"chat":{"Endpoint":"http://example.test","Key":"private","Model":"model"}}`,
		`{"chat":{"Endpoint":"https://example.test","Model":"model","Files":["../secret"]}}`,
		`{"chat":{"Endpoint":"https://example.test","Model":"model","Typo":true}}`,
	} {
		write(raw)
		if _, err := loadAPIProfiles(path); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
	write(`{"review":{"Endpoint":"https://example.test","Key":"private","Model":"model"}}`)
	profiles, err := loadAPIProfiles(path)
	if err != nil {
		t.Fatal(err)
	}
	a := agent{tools: []string{"Synaxis"}, apiProfiles: profiles}
	m := a.machineInfo()
	b, _ := json.Marshal(m)
	if bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("example.test")) || m.APIModels["review"] != "model" {
		t.Fatal("wrong inventory")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAPIProfiles(path); err == nil {
		t.Fatal("accepted readable profile file")
	}
	c := Command{Tool: "Synaxis", Profile: "review", Input: "Hello", OneShot: &runOptions{}}
	p := new(proc)
	input, err := a.prepareAPI(c, p, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var first apiTurn
	if json.NewDecoder(input).Decode(&first) != nil || !validThread(c.Tool, first.Thread) {
		t.Fatal("invalid thread")
	}
	p.messages = append(p.messages, apiMessage{"assistant", "world"})
	c.Input = "again"
	input, err = a.prepareAPI(c, new(proc), p, first.Thread)
	if err != nil {
		t.Fatal(err)
	}
	var next apiTurn
	if json.NewDecoder(input).Decode(&next) != nil || len(next.History) != 3 || next.History[1].Content != "world" || next.Thread != first.Thread {
		t.Fatal("lost context")
	}
}
func TestNativeReadApproval(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("demo.txt", []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("demo.txt", "link"); err != nil {
		t.Fatal(err)
	}
	turn := apiTurn{Config: apiProfile{Files: []string{"demo.txt", "link"}}}
	call := apiCall{ID: "1"}
	call.Function.Name = "read_file"
	call.Function.Arguments = `{"name":"demo.txt"}`
	if _, err := turn.readFile(call, func(io.Reader) bool { return false }); err == nil {
		t.Fatal("read without approval")
	}
	allow := func(io.Reader) bool { return true }
	if text, err := turn.readFile(call, allow); err != nil || text != "sample" {
		t.Fatal("read failed")
	}
	for _, name := range []string{"link", "other", "../demo.txt"} {
		call.Function.Arguments = fmt.Sprintf(`{"name":%q}`, name)
		if _, err := turn.readFile(call, allow); err == nil {
			t.Fatal(name)
		}
	}
}
func TestNativeToolLoop(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("README.md", []byte("fixture text"), 0600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", "socket")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("SYNAXIS_PERMISSION_SOCKET", "socket")
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var req hookRequest
		if json.NewDecoder(conn).Decode(&req) == nil && req.Tool == "ShareFile" && bytes.Contains(req.Input, []byte("README.md")) {
			json.NewEncoder(conn).Encode("allow")
		}
	}()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Error("missing authorization")
		}
		if !bytes.Contains(body, []byte("fixture text")) {
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"id":"1","index":0,"function":{"name":"read_file","arguments":"{\"name\":\"README.md\"}"}}]},"finish_reason":"tool_calls"}]}`)
		} else {
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Reviewed"},"finish_reason":"stop"}]}`)
		}
		fmt.Fprintln(w, `data: {"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second
	turn := apiTurn{Thread: "11111111-1111-1111-1111-111111111111", Config: apiProfile{Endpoint: srv.URL, Key: "fixture-key", Files: []string{"README.md"}, Model: "test", InputPerMillion: 1, OutputPerMillion: 2}}
	var output bytes.Buffer
	if err := turn.run(client, json.NewEncoder(&output)); err != nil {
		t.Fatal(err)
	}
	var u usageReader
	u.read("Synaxis", output.Bytes(), true)
	if u.thread != turn.Thread || u.answer.String() != "Reviewed" || u.totals.Input == nil || *u.totals.Input != 200 || u.totals.EstimatedUSD == nil || *u.totals.EstimatedUSD != 0.00024 || strings.Contains(output.String(), "fixture") {
		t.Fatal(output.String())
	}
}

func TestNativeWorkerContinuation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []apiMessage }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) == 0 {
			t.Error("missing prompt")
			return
		}
		if req.Messages[len(req.Messages)-1].Content == "again" && (len(req.Messages) != 3 || req.Messages[1].Content != "answer") {
			t.Error("missing context")
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"answer"},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer srv.Close()
	root, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := agent{root: t.TempDir(), launchRoot: root, workspaceRoot: root.Name(), tools: []string{"Synaxis"}, apiProfiles: map[string]apiProfile{"test": {Endpoint: srv.URL, Model: "test"}}}
	for _, cmd := range []Command{
		{Action: "start", Tool: "Synaxis", ID: "first", Profile: "test", Input: "hello", OneShot: &runOptions{}},
		{Action: "start", ID: "branch", Parent: "first", Input: "again", ForkAt: "latest"},
		{Action: "start", ID: "second", Parent: "first", Input: "again"},
		{Action: "start", Tool: "Synaxis", ID: "third", Profile: "test", TaskID: "assignment", Input: "review"},
	} {
		a.apply(cmd)
		deadline := time.Now().Add(10 * time.Second)
		for {
			a.Lock()
			if len(a.jobs) == 0 || a.jobs[len(a.jobs)-1].ID != cmd.ID {
				a.Unlock()
				t.Fatal("rejected", cmd.ID)
			}
			p := a.jobs[len(a.jobs)-1]
			if p.Status != "running" {
				if cmd.ID == "branch" && (p.Parent != "" || p.BranchedFrom != "first" || !a.jobs[0].CanContinue || p.thread == a.jobs[0].thread) {
					a.Unlock()
					t.Fatal("branch consumed the original conversation")
				}
				status, output, can := p.Status, string(p.Output), p.CanContinue
				a.Unlock()
				if status != "exited" || !strings.Contains(output, "answer") || can != (cmd.TaskID == "") {
					t.Fatalf("%s %s %s", cmd.ID, status, output)
				}
				break
			}
			a.Unlock()
			if time.Now().After(deadline) {
				t.Fatal("turn timeout")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

func TestNativeRecoveryRequiresMatchingProfileAndTranscript(t *testing.T) {
	home := t.TempDir()
	key := filepath.Join(home, "key")
	if err := os.WriteFile(key, []byte(strings.Repeat("12", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNAXIS_RESUME_TRANSCRIPT", "1")
	store, err := openRecovery(home, key, "fixture", "http://example.test")
	if err != nil {
		t.Fatal(err)
	}
	profiles := map[string]apiProfile{"review": {Endpoint: "https://example.test", Model: "demo", Key: "fixture-key"}}
	worker := func() *agent {
		return &agent{root: home, tools: []string{"Synaxis"}, recovery: store, apiProfiles: profiles}
	}
	if _, err := ensureProfile(home, "Synaxis", "review"); err != nil {
		t.Fatal(err)
	}
	a := worker()
	a.jobs = []*proc{{Session: &Session{ID: "test", Tool: "Synaxis", Profile: "review", Status: "exited", CanContinue: true, OneShot: &runOptions{}, WorkDir: home}, thread: "11111111-1111-1111-1111-111111111111", messages: []apiMessage{{"user", "private words"}, {"assistant", "answer"}}, saved: time.Now()}}
	if err := a.persistRecovery(); err != nil {
		t.Fatal(err)
	}
	saved, err := store.read()
	if err != nil || len(saved) != 1 {
		t.Fatal(err)
	}
	data, _ := json.Marshal(saved)
	if bytes.Contains(data, []byte("fixture-key")) {
		t.Fatal("stored API key")
	}
	b := worker()
	if err := b.restore(); err != nil || len(b.jobs) != 1 || len(b.jobs[0].messages) != 2 {
		t.Fatal("lost context", err)
	}
	profiles["review"] = apiProfile{Endpoint: "https://other.test", Model: "demo"}
	c := worker()
	if err := c.restore(); err != nil || len(c.jobs) != 0 {
		t.Fatal("continued under different profile", err)
	}
	store.extended = false
	if err := a.persistRecovery(); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.read(); err != nil || len(saved) != 0 {
		t.Fatal("retained context without opt-in")
	}
}
