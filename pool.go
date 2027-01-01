package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

// Connections stay local. Notifications only wake readers, which always
// reread committed state. The stream timers also cover listener outages.
type wakeup struct {
	sync.Mutex
	next chan struct{}
}

func (w *wakeup) wait() <-chan struct{} {
	w.Lock()
	defer w.Unlock()
	if w.next == nil {
		w.next = make(chan struct{})
	}
	return w.next
}

func (w *wakeup) signal() {
	w.Lock()
	defer w.Unlock()
	if w.next != nil {
		close(w.next)
		w.next = nil
	}
}

type pool struct {
	pairs             *pairings
	db                *sql.DB
	admin             string
	keys, mcp         map[string]string
	box               cipher.AEAD
	push              *alertSender
	updates, commands wakeup
}

func openPool(ctx context.Context, url, admin, cacheKey string, keys, mcp map[string]string, sender *alertSender) (*pool, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(16)
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err = migrate(startup, db); err != nil {
		db.Close()
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, []byte(cacheKey), nil, "synaxis/live-cache/v1", 32)
	if err != nil {
		db.Close()
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		db.Close()
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		db.Close()
		return nil, err
	}
	p := &pool{db: db, admin: admin, keys: keys, mcp: mcp, box: box}
	p.pairs, _ = newPairs(db, "", keys)
	if sender != nil && sender.push != nil {
		if err := sender.push.bind(startup, db, ""); err != nil {
			db.Close()
			return nil, err
		}
	}
	p.push = sender
	go p.listen(ctx, url)
	go p.maintain(ctx)
	if sender != nil {
		go dispatchBudgets(ctx, sender, p.budgetRun)
	}
	return p, nil
}

func (p *pool) listen(ctx context.Context, url string) {
	l := pq.NewListener(url, time.Second, 15*time.Second, nil)
	defer l.Close()
	if err := l.Listen("synaxis_events"); err != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case n, ok := <-l.NotificationChannel():
			if !ok {
				return
			}
			p.updates.signal()
			if n == nil || n.Extra == "commands" {
				p.commands.signal()
			}
		}
	}
}

// Transient frames are encrypted before leaving the process. They are
// disposable on database crash or failover, unlike the filtered command outbox.
type sample struct {
	Last, Quiet time.Time
	Offset      int64
	Ack         bool
	Partial     activitySummary
}
type frame struct {
	Chat   *chatPage    `json:",omitempty"`
	Recent []hostSample `json:",omitempty"`
	// Owner-only response data belongs in the encrypted, transient frame,
	// never in Node (which is broadcast to all dashboard roles).
	Captions             map[string]codexCaption `json:",omitempty"`
	Login                *loginFrame             `json:",omitempty"`
	LoginUntil           time.Time               `json:",omitzero"`
	Node                 Node
	Connection, Instance string
	Seq                  int
	Queue                []Command
	Observations         map[string]sample
}

func (p *pool) readFrames(tx *sql.Tx, name string, keys map[string]string) (map[string]*peer, error) {
	rows, err := tx.Query("SELECT name,frame FROM synaxis_clients WHERE ($1='' OR name=$1) AND seen>now()-interval '30 seconds'", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	peers := map[string]*peer{}
	for rows.Next() {
		var client string
		var blob []byte
		if err = rows.Scan(&client, &blob); err != nil {
			return nil, err
		}
		if keys[client] == "" {
			continue
		}
		raw, err := p.box.Open(nil, nil, blob, []byte(client))
		if err != nil {
			return nil, err
		}
		var f frame
		if err = json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		a := &peer{recent: f.Recent, Node: f.Node, captions: f.Captions, instance: f.Instance, connection: f.Connection, seq: f.Seq, queue: f.Queue, observations: map[string]*observation{}}
		if f.Chat != nil && time.Now().Before(f.Chat.Until) {
			a.chat = f.Chat
		}
		if f.Login != nil && time.Now().Before(f.LoginUntil) {
			a.login, a.loginUntil = f.Login, f.LoginUntil
		}
		for id, o := range f.Observations {
			a.observations[id] = &observation{o.Last, o.Quiet, o.Offset, o.Ack, o.Partial}
		}
		peers[client] = a
	}
	return peers, rows.Err()
}

func (p *pool) writeFrame(tx *sql.Tx, a *peer) error {
	f := frame{Recent: a.recent, Node: a.Node, Captions: a.captions, Connection: a.connection, Instance: a.instance, Seq: a.seq, Queue: a.queue, Observations: map[string]sample{}}
	if a.chat != nil && time.Now().Before(a.chat.Until) {
		f.Chat = a.chat
	}
	if a.login != nil && time.Now().Before(a.loginUntil) {
		f.Login, f.LoginUntil = a.login, a.loginUntil
	}
	for id, o := range a.observations {
		f.Observations[id] = sample{o.last, o.quietSince, o.offset, o.acknowledged, o.partial}
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	blob := p.box.Seal(nil, nil, raw, []byte(a.Name))
	_, err = tx.Exec(`INSERT INTO synaxis_clients VALUES($1,$2,$3) ON CONFLICT(name) DO UPDATE SET seen=excluded.seen,frame=excluded.frame`, a.Name, a.Seen, blob)
	return err
}

type unit struct {
	h     *history
	b     *board
	peers map[string]*peer
	dirty string
}

func (p *pool) view(u *unit) *hubView {
	return newHub(p.admin, p.keys, u.h, u.b, u.peers, map[string]time.Time{})
}

// Each attempt builds a fresh domain view from a consistent snapshot.
// Network I/O and responses must stay outside this retry boundary.
func (p *pool) run(ctx context.Context, name string, board, live bool, fn func(*unit) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for i := 0; ; i++ {
		err := p.attempt(ctx, name, board, live, fn)
		var pg *pq.Error
		if i >= 12 || !errors.As(err, &pg) || (pg.Code != "40001" && pg.Code != "40P01") {
			return err
		}
		time.Sleep(time.Duration(i+1) * time.Millisecond)
	}
}

func (p *pool) attempt(ctx context.Context, name string, board, live bool, fn func(*unit) error) error {
	tx, err := p.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st := &clusterStore{tx: tx}
	pairs, err := readPairs(ctx, tx, false)
	if err != nil {
		return err
	}
	keys := pairs.names(p.keys)
	h, b, err := st.load(keys, p.mcp, name, board)
	if err != nil {
		return err
	}
	h.pairs = pairs
	h.enabled = p.push != nil
	u := &unit{h: h, b: b}
	if live {
		if err = h.loadRollout(); err != nil {
			return err
		}
		u.peers, err = p.readFrames(tx, name, keys)
		if err != nil {
			return err
		}
	}
	err = fn(u)
	if st.err != nil {
		return st.err
	}
	if err != nil {
		return err
	}
	event := "update"
	if u.dirty != "" {
		a := u.peers[u.dirty]
		if err = p.writeFrame(tx, a); err != nil {
			return err
		}
		if len(a.queue) > 0 {
			event = "commands"
		}
	}
	if st.changed || u.dirty != "" {
		if _, err = tx.Exec("SELECT pg_notify('synaxis_events',$1)", event); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Serialization retries must never dispatch an uncommitted warning.
	p.push.notifyPressure(st.pressure)
	return nil
}

func (p *pool) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stream/{name}", p.stream)
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		dashboard(w, r, p.admin, func() (map[string]Node, <-chan struct{}) {
			changed := p.updates.wait()
			var nodes map[string]Node
			err := p.run(r.Context(), "", false, true, func(u *unit) error { nodes, _ = p.view(u).snapshot(); return nil })
			if err != nil {
				return nil, nil
			}
			return nodes, changed
		})
	})
	for _, path := range []string{scanRoute, "/api", "GET /mobile-alerts", "GET /history", "POST /sync/{name}", "POST /tasks", "POST /tasks/{client}", "GET /tasks/{client}/agents"} {
		mux.HandleFunc(path, p.request)
	}
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	return mux
}

// Buffer the small JSON API response until its transaction commits. A
// serialization retry must never leak a discarded session ID to a caller.
type apiResult struct {
	bytes.Buffer
	headers http.Header
	status  int
}

func (w *apiResult) Header() http.Header { return w.headers }

func (w *apiResult) WriteHeader(status int) { w.status = status }

func (p *pool) request(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	scan := r.Pattern == scanRoute
	key := p.admin
	limit := int64(64 << 10)
	if imageUpload(r) {
		limit = imageCommandLimit
	}
	if name != "" {
		key = p.keys[name]
		limit = 8 << 20
		if scan {
			limit = scanBodyLimit
		}
	} else if actor := r.PathValue("client"); actor != "" {
		key = p.mcp[actor]
	}
	if name != "" && !p.pairs.allows(r, name, p.keys) || name == "" && !authorized(r, key) {
		w.WriteHeader(401)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	var cmd Command
	write := r.URL.Path == "/api" && r.Method == "POST"
	if write {
		if json.Unmarshal(raw, &cmd) != nil {
			w.WriteHeader(400)
			return
		}
		// Workflow budget checks need retained history across destinations.
		if cmd.Action != "start-rollout" && cmd.Action != "stop-rollout" && cmd.Action != "supervise" && !(cmd.Action == "start" && cmd.TaskID != "") {
			name = cmd.Node
		}
	}
	tasks := r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/tasks")
	var result *apiResult
	err = p.run(r.Context(), name, tasks || write || r.PathValue("name") != "", !scan && !tasks && r.URL.Path != "/history" && r.URL.Path != "/mobile-alerts", func(u *unit) error {
		result = &apiResult{headers: make(http.Header), status: 200}
		req := r.Clone(r.Context())
		req.Body = io.NopCloser(bytes.NewReader(raw))
		if scan {
			u.b.scanProjects(result, req, p.keys)
		} else if tasks {
			actor := r.PathValue("client")
			u.b.handle(result, req, actor, key)
		} else {
			p.view(u).handler.ServeHTTP(result, req)
		}
		if result.status >= 400 {
			return errResponse
		}
		if !scan && r.PathValue("name") != "" {
			u.dirty = name
			u.peers[name].connection = rand.Text()
		}
		if write && u.peers[cmd.Node] != nil {
			u.dirty = cmd.Node
		}
		return nil
	})
	if err != nil && !errors.Is(err, errResponse) {
		http.Error(w, "Shared state unavailable", 503)
		return
	}
	for k, v := range result.Header() {
		w.Header()[k] = v
	}
	w.WriteHeader(result.status)
	w.Write(result.Bytes())
}

var errResponse = errors.New("rejected request")

func (p *pool) stream(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !p.pairs.allows(r, name, p.keys) {
		w.WriteHeader(401)
		return
	}
	id := rand.Text()
	ready := make(chan struct{})
	first := true
	clientStream(w, r, func(report Report) bool {
		raw, err := json.Marshal(report)
		if err != nil {
			return false
		}
		err = p.run(r.Context(), name, true, true, func(u *unit) error {
			if !u.h.pairs.allows(r, name, p.keys) {
				return errResponse
			}
			a := u.peers[name]
			if !first && (a == nil || a.connection != id || a.instance != report.Instance) {
				return errResponse
			}
			var copy Report
			if err := json.Unmarshal(raw, &copy); err != nil {
				return err
			}
			if first {
				// Restore only replay-safe work. Preserve the sequence high
				// water mark even if a volatile command was dropped.
				if a != nil {
					u.peers[name] = &peer{recent: a.recent, Node: Node{HostWarnings: a.HostWarnings}}
				}
			}
			if !p.view(u).accept(name, copy, !first) {
				return errResponse
			}
			if first && a != nil && a.instance == report.Instance {
				u.peers[name].seq = max(u.peers[name].seq, a.seq)
			}
			u.peers[name].connection = id
			u.dirty = name
			return nil
		})
		if err != nil {
			return false
		}
		if first {
			first = false
			close(ready)
		}
		return true
	}, func() ([]Command, <-chan struct{}) {
		select {
		case <-ready:
		default:
			return nil, ready
		}
		changed := p.commands.wait()
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		tx, err := p.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, changed
		}
		defer tx.Rollback()
		pairs, err := readPairs(ctx, tx, false)
		if err != nil || !pairs.allows(r, name, p.keys) {
			return nil, changed
		}
		peers, err := p.readFrames(tx, name, pairs.names(p.keys))
		if a := peers[name]; err == nil && a != nil && a.connection == id {
			return a.queue, changed
		}
		return nil, changed
	})
}

func (p *pool) maintain(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if now.Second() == 0 {
				_, _ = p.db.ExecContext(ctx, "DELETE FROM synaxis_host_minutes WHERE stamp < now()-interval '25 hours'")
			}
			if now.Second()%10 == 0 {
				_, _ = p.db.ExecContext(ctx, "DELETE FROM synaxis_clients WHERE seen<now()-interval '30 seconds'")
			}
			if p.push != nil {
				var pending bool
				if err := p.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM synaxis_sessions WHERE payload->>'Alert'='pending')").Scan(&pending); err == nil && pending {
					p.deliver(ctx, now.UTC(), p.push)
				}
			}
		}
	}
}

func (p *pool) deliver(ctx context.Context, now time.Time, sender *alertSender) {
	var name string
	var next record
	lease := now.Add(30 * time.Second)
	err := p.run(ctx, "", false, false, func(u *unit) error {
		name = ""
		for client, rows := range u.h.rows {
			for _, r := range rows {
				if r.Alert == "pending" && (r.RetryAt == nil || !r.RetryAt.After(now)) && (name == "" || r.FirstSeen.Before(next.FirstSeen)) {
					name, next = client, r
				}
			}
		}
		if name == "" {
			return nil
		}
		rows := u.h.rows[name]
		for i := range rows {
			if rows[i].ID == next.ID {
				rows[i].RetryAt = &lease
			}
		}
		return u.h.save(name, rows)
	})
	if err != nil || name == "" {
		return
	}
	ok, retry := sender.send(ctx, name, next)
	if ctx.Err() != nil {
		return
	}
	err = p.run(ctx, name, false, false, func(u *unit) error {
		for _, r := range u.h.rows[name] {
			if r.ID == next.ID && r.RetryAt != nil && r.RetryAt.Equal(lease) {
				u.h.finishAlert(name, next, ok, retry)
				break
			}
		}
		return nil
	})
	if err != nil {
		log.Print("Could not finalize shared notification")
	}
}

// Avoid loading retained history when there are no active budget watches.
func (p *pool) budgetRun(ctx context.Context, fn func(*board) error) error {
	var enabled bool
	err := p.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM synaxis_projects WHERE payload->>'NotifyBudget'='true' AND payload->>'Archived'='false')`).Scan(&enabled)
	if err != nil || !enabled {
		return err
	}
	return p.run(ctx, "", true, false, func(u *unit) error { return fn(u.b) })
}
