package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// scripts/test-failover.sh provisions a disposable, empty test database.
func TestSharedReplicas(t *testing.T) {
	url := os.Getenv("SYNAXIS_TEST_POSTGRES")
	if url == "" {
		t.Skip("needs disposable PostgreSQL")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const admin = "test-admin-only-1234567890"
	const client = "test-worker-only-123456789"
	var replicas []*pool
	var servers []*httptest.Server
	for range 3 {
		p, err := openPool(ctx, url, admin, admin, map[string]string{"desk": client, "peer": client + "-peer"}, map[string]string{"desk": client + "-mcp", "peer": client + "-peer-mcp"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer p.db.Close()
		replicas = append(replicas, p)
		server := httptest.NewServer(p.routes())
		defer server.Close()
		servers = append(servers, server)
	}
	t.Run("mobile subscriptions across replicas", func(t *testing.T) {
		testBackgroundScope(t, newAccounts(replicas[0].db, "", ""), newAccounts(replicas[1].db, "", ""), replicas[2].routes(), false)
	})
	t.Run("access events across replicas", func(t *testing.T) {
		var writes sync.WaitGroup
		for _, p := range replicas {
			writes.Go(func() { newAccounts(p.db, "", "").recordAccess("viewer") })
		}
		writes.Wait()
		rows, err := newAccounts(replicas[1].db, "", "").accessHistory(ctx, "")
		if err != nil || len(rows) != len(replicas) {
			t.Fatal("missing audit events", err)
		}
	})
	t.Run("shared browser push", func(t *testing.T) {
		var writes sync.WaitGroup
		for i, p := range replicas {
			writes.Go(func() {
				b := &browserPush{}
				if err := b.bind(ctx, p.db, ""); err != nil {
					t.Error(err)
					return
				}
				sub := fixtureSubscription(t, string(rune('a'+i)))
				_, err := b.state(ctx, func(s *pushState) error { s.Devices = append(s.Devices, sub); return nil })
				if err != nil {
					t.Error(err)
				}
			})
		}
		writes.Wait()
		s, err := (&browserPush{db: replicas[0].db}).state(ctx, nil)
		if err != nil || len(s.Devices) != 3 {
			t.Fatal("registrations lost", err)
		}
	})
	t.Run("concurrent project uploads", func(t *testing.T) {
		db := replicas[0].db
		if _, err := db.ExecContext(ctx, `INSERT INTO synaxis_projects VALUES('fixture',0,'{"ID":"fixture"}')`); err != nil {
			t.Fatal(err)
		}
		defer db.ExecContext(ctx, "DELETE FROM synaxis_projects WHERE id='fixture'")
		defer db.ExecContext(ctx, "DELETE FROM synaxis_files WHERE project='fixture'")
		var group sync.WaitGroup
		for _, p := range replicas {
			group.Go(func() {
				handler := newAccounts(p.db, "", admin).routes(http.NotFoundHandler(), admin)
				req := httptest.NewRequest("POST", "/auth/files/fixture", strings.NewReader("test"))
				req.Header.Set("Authorization", "Bearer "+admin)
				req.Header.Set("X-Synaxis-Filename", "input.dat")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				if w.Code != 200 {
					t.Errorf("upload status %d", w.Code)
				}
			})
		}
		group.Wait()
		var raw []byte
		var files []projectFile
		if err := db.QueryRowContext(ctx, "SELECT payload FROM synaxis_files WHERE project='fixture'").Scan(&raw); err != nil || json.Unmarshal(raw, &files) != nil || len(files) != len(replicas) {
			t.Fatalf("lost upload, got %d files, err %v", len(files), err)
		}
	})
	t.Run("paired client across replicas", func(t *testing.T) {
		key := strings.Repeat("3", 64)
		rows, code := replicas[0].pairs.change(ctx, pairInput{Action: "request", Name: "paired", Digest: pairDigest(key)}, time.Now())
		if code != 200 {
			t.Fatal(code)
		}
		input := pairInput{Action: "approve", Name: "paired", ID: rows[0].ID}
		var winners atomic.Int32
		var wg sync.WaitGroup
		for _, rep := range replicas {
			wg.Go(func() {
				if _, status := rep.pairs.change(ctx, input, time.Now()); status == 200 {
					winners.Add(1)
				}
			})
		}
		wg.Wait()
		if winners.Load() != 1 {
			t.Fatal(winners.Load())
		}
		dial := func(i int) (*websocket.Conn, *http.Response, error) {
			return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(servers[i].URL, "http")+"/stream/paired", http.Header{"Authorization": []string{"Bearer " + key}})
		}
		for i := range replicas {
			c, _, err := dial(i)
			if err != nil {
				t.Fatal(err)
			}
			c.Close()
		}
		input.Action = "revoke"
		if _, code = replicas[2].pairs.change(ctx, input, time.Now()); code != 200 {
			t.Fatal(code)
		}
		for i := range replicas {
			c, resp, err := dial(i)
			if c != nil {
				c.Close()
			}
			if err == nil || resp == nil || resp.StatusCode != 401 {
				t.Fatal("revoked credential accepted")
			}
			resp.Body.Close()
		}
	})
	checkFirstSetup(t, newAccounts(replicas[0].db, "", ""), newAccounts(replicas[1].db, "", ""))
	testOwnerFactor(t, newAccounts(replicas[0].db, "", ""), newAccounts(replicas[1].db, "", ""))
	testPhone(t, newAccounts(replicas[0].db, "", ""), newAccounts(replicas[1].db, "", ""))
	post := func(i int, path, body string) []byte {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+admin)
		w := httptest.NewRecorder()
		servers[i].Config.Handler.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	t.Run("project scan across replicas", func(t *testing.T) {
		for i := range 2 {
			r := httptest.NewRequest("POST", "/projects/scan/desk", strings.NewReader(`[{"Path":"/projects/scan-example","Tools":["Codex"]}]`))
			r.Header.Set("Authorization", "Bearer "+client)
			w := httptest.NewRecorder()
			servers[i].Config.Handler.ServeHTTP(w, r)
			var result scanResult
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Added != 1-i || result.Existing != i {
				t.Fatal(w.Code, w.Body.String())
			}
		}
		var list taskList
		if json.Unmarshal(post(2, "/tasks", `{"Action":"list"}`), &list) != nil || len(list.Projects) != 1 || list.Projects[0].Name != "scan-example" {
			t.Fatal(list.Projects)
		}
	})
	socket := func(i int, path string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(servers[i].URL, "http")+path, http.Header{"Authorization": []string{"Bearer " + client}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(12 * time.Second))
		return c
	}
	ui := socket(1, "/events")
	defer ui.Close()
	if err := ui.WriteJSON(admin); err != nil {
		t.Fatal(err)
	}
	waitFor := func(text string) {
		for {
			var nodes map[string]Node
			if err := ui.ReadJSON(&nodes); err != nil {
				t.Fatal(err)
			}
			for _, s := range nodes["desk"].Sessions {
				if string(s.Output) == text {
					return
				}
			}
		}
	}
	agent := socket(0, "/stream/desk")
	defer agent.Close()
	report := Report{Instance: "test-instance", CodexCaptions: map[string]codexCaption{"example": {Title: "private-caption"}}, Node: Node{CanJoinCodex: true, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Sessions: []*Session{{ID: "demo", Status: "running", Output: []byte("private-terminal-text")}}}}
	report.Host = &hostUsage{Sampled: time.Now(), GPUs: []gpuUsage{{Busy: 98}}}
	if err := agent.WriteJSON(report); err != nil {
		t.Fatal(err)
	}
	waitFor("private-terminal-text")
	t.Run("daily metrics across replicas", func(t *testing.T) {
		r := httptest.NewRequest("GET", "/history?metrics=desk", nil)
		r.Header.Set("Authorization", "Bearer "+admin)
		w := httptest.NewRecorder()
		servers[2].Config.Handler.ServeHTTP(w, r)
		var rows []hostSample
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].GPU == nil || *rows[0].GPU != 98 || strings.Contains(w.Body.String(), "private-") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	if !bytes.Contains(post(2, "/api", `{"Action":"codex-captions","Node":"desk"}`), []byte("private-caption")) {
		t.Fatal("owner could not retrieve caption across replicas")
	}
	req := httptest.NewRequest("GET", "/tasks/peer/agents", nil)
	req.Header.Set("Authorization", "Bearer "+client+"-peer-mcp")
	directoryResponse := httptest.NewRecorder()
	servers[2].Config.Handler.ServeHTTP(directoryResponse, req)
	var roster agentDirectory
	if directoryResponse.Code != 200 || json.Unmarshal(directoryResponse.Body.Bytes(), &roster) != nil || len(roster.Agents) != 1 || roster.Agents[0].Available != 11 || roster.Agents[0].Running != 1 || strings.Contains(directoryResponse.Body.String(), "private-") {
		t.Fatal("invalid cross-replica MCP directory", directoryResponse.Code, directoryResponse.Body.String())
	}
	var wg sync.WaitGroup
	const count = 6
	for i := range count {
		wg.Go(func() {
			post(i%3, "/api", fmt.Sprintf(`{"Action":"stop","Node":"desk","ID":"job%d"}`, i))
			post(i%3, "/tasks", fmt.Sprintf(`{"Action":"propose","To":"desk","Description":"work %d"}`, i))
		})
	}
	wg.Wait()
	var list taskList
	if err := json.Unmarshal(post(2, "/tasks", `{"Action":"list"}`), &list); err != nil || len(list.Tasks) != count {
		t.Fatalf("concurrent tasks: %v %d", err, len(list.Tasks))
	}
	post(2, "/api", `{"Action":"input","Node":"desk","ID":"demo","Input":"private-transient-input"}`)
	receive := func(c *websocket.Conn, n int) []Command {
		for {
			var commands []Command
			if err := c.ReadJSON(&commands); err != nil {
				t.Fatal(err)
			}
			if len(commands) >= n {
				return commands
			}
		}
	}
	queue := receive(agent, count+1)
	seen := map[string]bool{}
	for i, c := range queue {
		if c.Seq != i+1 || seen[c.ID] {
			t.Fatalf("duplicate command %d", i)
		}
		seen[c.ID] = true
	}
	db := replicas[2].db
	var frame []byte
	if err := db.QueryRow("SELECT frame FROM synaxis_clients WHERE name='desk'").Scan(&frame); err != nil || bytes.Contains(frame, []byte("private-")) {
		t.Fatalf("live frame: %v", err)
	}
	replacement := socket(2, "/stream/desk")
	defer replacement.Close()
	report.Sessions[0].Output = []byte("replacement")
	report.Sessions[0].Offset = 21
	if err := replacement.WriteJSON(report); err != nil {
		t.Fatal(err)
	}
	replay := receive(replacement, count)
	if len(replay) != count || replay[count-1].Action != "stop" {
		t.Fatal("volatile input replayed")
	}
	_ = agent.WriteJSON(report)
	for {
		var commands []Command
		if err := agent.ReadJSON(&commands); err != nil {
			if strings.Contains(err.Error(), "timeout") {
				t.Fatal("stale stream still open")
			}
			break
		}
	}
	report.Ack = count
	report.Sessions[0].Offset += int64(len("replacement"))
	report.Sessions[0].Output = []byte("acked")
	if err := replacement.WriteJSON(report); err != nil {
		t.Fatal(err)
	}
	waitFor("acked")
	var n int
	if err := db.QueryRow("SELECT count(*) FROM synaxis_commands").Scan(&n); err != nil || n != 0 {
		t.Fatalf("durable queue: %v %d", err, n)
	}
	// Two operators on separate replicas race to dispatch one approved stage.
	var proj project
	if err := json.Unmarshal(post(0, "/tasks", `{"Action":"project","Project":{"Name":"Replica test","Goal":"Build"}}`), &proj); err != nil {
		t.Fatal(err)
	}
	post(1, "/tasks", fmt.Sprintf(`{"Action":"workflow","ProjectID":"%s","Description":"Delivery","Stages":[{"Number":1,"To":"desk","Description":"Build"},{"Number":2,"To":"desk","Description":"Review"}]}`, proj.ID))
	fetch := func() taskList {
		var board taskList
		if err := json.Unmarshal(post(2, "/tasks", `{"Action":"list"}`), &board); err != nil || len(board.Tasks) < 2 {
			t.Fatalf("missing workflow: %v", err)
		}
		return board
	}
	stage := fetch().Tasks[0]
	post(2, "/tasks", fmt.Sprintf(`{"Action":"approve","ID":"%s"}`, stage.ID))
	var started atomic.Int32
	for i := range 2 {
		wg.Go(func() {
			r := httptest.NewRequest("POST", "/api", strings.NewReader(fmt.Sprintf(`{"Node":"desk","Action":"start","Profile":"default","Tool":"Codex","TaskID":"%s"}`, stage.ID)))
			r.Header.Set("Authorization", "Bearer "+admin)
			w := httptest.NewRecorder()
			servers[i].Config.Handler.ServeHTTP(w, r)
			if w.Code == 200 {
				started.Add(1)
			} else if w.Code != 409 {
				t.Errorf("dispatch: %d", w.Code)
			}
		})
	}
	wg.Wait()
	if started.Load() != 1 {
		t.Fatal("expected a single stage launch")
	}
	// Reports can cross already-sent command frames. Apply the same
	// sequence filter as the worker before interpreting a new command.
	var launch Command
	for launch.Seq <= report.Ack {
		batch := receive(replacement, 1)
		launch = batch[len(batch)-1]
	}
	if launch.TaskID != stage.ID || launch.Input != "Build" {
		t.Fatal("incorrect workflow launch")
	}
	report.Ack = launch.Seq
	report.Sessions[0].Offset += int64(len("acked"))
	report.Sessions[0].Output = []byte("review")
	report.Sessions = append(report.Sessions, &Session{ID: launch.ID, Status: "exited"})
	if err := replacement.WriteJSON(report); err != nil {
		t.Fatal(err)
	}
	waitFor("review")
	if fetch().Tasks[0].Status != "review" {
		t.Fatal("completed work did not enter review")
	}
	post(0, "/tasks", fmt.Sprintf(`{"Action":"publish","ID":"%s","SessionID":"%s","Result":"Ready"}`, stage.ID, launch.ID))
	if fetch().Tasks[1].Status != "pending" {
		t.Fatal("next stage did not unlock")
	}
	var calls atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond)
		fmt.Fprint(w, `{"status":1}`)
	}))
	defer endpoint.Close()
	if err := replicas[0].run(ctx, "desk", false, false, func(u *unit) error {
		rows := u.h.rows["desk"]
		rows[0].Alert = "pending"
		return u.h.save("desk", rows)
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range replicas {
		sender := newPushover("test", "test")
		sender.endpoint = endpoint.URL
		wg.Go(func() { p.deliver(ctx, time.Now().UTC(), sender) })
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("sent %d notifications", calls.Load())
	}
	for _, replica := range replicas {
		if err := replica.run(ctx, "desk", false, false, func(u *unit) error {
			row := u.h.rows["desk"][0]
			if row.Alert != "sent" || row.AlertLog == nil || len(*row.AlertLog) != 1 || (*row.AlertLog)[0].Outcome != "sent" {
				return fmt.Errorf("expected one shared accepted attempt")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("one eligible machine wins a pooled schedule", func(t *testing.T) {
		now := time.Now().UTC()
		if err := replicas[0].run(ctx, "", true, false, func(u *unit) error {
			return u.b.insert(task{ID: "placement", To: "desk", Description: "Review", Status: "waiting", Created: now, Updated: now, Schedule: &scheduledRun{Candidates: []string{"desk", "peer"}, Tool: "Codex", Profile: "work", At: now}})
		}); err != nil {
			t.Fatal(err)
		}
		var wins atomic.Int32
		for i, name := range []string{"desk", "peer"} {
			wg.Go(func() {
				var commands []Command
				err := replicas[i].run(ctx, name, true, false, func(u *unit) error {
					candidate := &peer{Node: Node{Name: name, Seen: now, Tools: []string{"Codex"}, TaskTools: []string{"Codex"}, Capacity: &launchPolicy{Limit: 2}, Machine: &machineInfo{Profiles: map[string][]string{"Codex": {"work"}}}}}
					var err error
					commands, err = u.b.advance(name, candidate, nil)
					return err
				})
				if err != nil {
					t.Error(err)
					return
				}
				wins.Add(int32(len(commands)))
			})
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatal("expected one committed placement", wins.Load())
		}
	})
	t.Run("project spending has one dispatcher across replicas", func(t *testing.T) {
		usd := 9.0
		err := replicas[0].run(ctx, "", true, false, func(u *unit) error {
			u.h.enabled = true
			p, err := u.b.saveProject(project{Name: "test", Goal: "test", BudgetUSD: 10, NotifyBudget: true})
			if err != nil {
				return err
			}
			if err = u.b.commit(append(u.b.tasks, task{ID: "budget-task", To: "desk", SessionID: "budget-run", Workflow: &factoryStage{ProjectID: p.ID}})); err != nil {
				return err
			}
			return u.h.save("desk", append(u.h.rows["desk"], record{ID: "budget-run", Usage: &runUsage{USD: &usd}}))
		})
		if err != nil {
			t.Fatal(err)
		}
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
		defer srv.Close()
		sender := &alertSender{endpoint: srv.URL, client: srv.Client()}
		var wg sync.WaitGroup
		for _, rep := range replicas {
			wg.Go(func() {
				if err := deliverBudget(ctx, sender, rep.budgetRun, time.Now().UTC()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if err := deliverBudget(ctx, sender, replicas[1].budgetRun, time.Now().UTC().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != 1 {
			t.Fatalf("sent %d alerts", calls.Load())
		}
	})
}
