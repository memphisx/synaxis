package main

import (
	"context"
	"crypto/ecdh"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"
)

type pushState struct {
	Private, Public string
	Devices         []wp.Subscription
}
type browserPush struct {
	mu            sync.Mutex
	db            *sql.DB
	file, contact string
	client        *http.Client
}

var errPushState = errors.New("cannot load web push registrations")
var errPushFull = errors.New("web push registration limit reached")

// Only send to recognized browser delivery services. Never follow redirects
// or let a subscription select another HTTPS destination.
func validSubscription(s wp.Subscription) bool {
	u, err := url.Parse(s.Endpoint)
	if err != nil || len(s.Endpoint) > 3072 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || len(u.Path) < 2 {
		return false
	}
	switch u.Host {
	case "fcm.googleapis.com", "updates.push.services.mozilla.com", "web.push.apple.com":
	default:
		return false
	}
	auth, err := base64.RawURLEncoding.DecodeString(s.Keys.Auth)
	if err != nil || len(auth) != 16 {
		return false
	}
	k, err := base64.RawURLEncoding.DecodeString(s.Keys.P256dh)
	if err != nil {
		return false
	}
	_, err = ecdh.P256().NewPublicKey(k)
	return err == nil
}
func (s pushState) valid() bool {
	k, err := base64.RawURLEncoding.DecodeString(s.Private)
	if err != nil || len(s.Devices) > 12 {
		return false
	}
	private, err := ecdh.P256().NewPrivateKey(k)
	if err != nil || base64.RawURLEncoding.EncodeToString(private.PublicKey().Bytes()) != s.Public {
		return false
	}
	seen := map[string]bool{}
	for _, sub := range s.Devices {
		if !validSubscription(sub) || seen[sub.Endpoint] {
			return false
		}
		seen[sub.Endpoint] = true
	}
	return true
}

// Serialize changes on a single shared row. Network delivery uses a snapshot
// after releasing the transaction and never holds the history lock.
func (p *browserPush) state(ctx context.Context, update func(*pushState) error) (pushState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var raw []byte
	var tx *sql.Tx
	var err error
	var s pushState
	if p.db != nil {
		tx, err = p.db.BeginTx(ctx, nil)
		if err != nil {
			return s, err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "INSERT INTO synaxis_webpush(singleton,payload) VALUES(true,$1) ON CONFLICT DO NOTHING", []byte("{}")); err != nil {
			return s, err
		}
		err = tx.QueryRowContext(ctx, "SELECT payload FROM synaxis_webpush WHERE singleton FOR UPDATE").Scan(&raw)
	} else {
		raw, err = os.ReadFile(p.file)
		if os.IsNotExist(err) {
			raw = []byte("{}")
			err = nil
		}
	}
	if err != nil {
		return s, err
	}
	fresh := string(raw) == "{}"
	if fresh {
		s.Private, s.Public, err = wp.GenerateVAPIDKeys()
		if err != nil {
			return s, err
		}
	} else if json.Unmarshal(raw, &s) != nil || !s.valid() {
		return s, errPushState
	}
	if update != nil {
		if err = update(&s); err != nil {
			return s, err
		}
	}
	if fresh || update != nil {
		if !s.valid() {
			return s, errPushState
		}
		if tx == nil {
			return s, saveJSON(p.file, s)
		}
		raw, err = json.Marshal(s)
		if err != nil {
			return s, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE synaxis_webpush SET payload=$1 WHERE singleton", raw); err != nil {
			return s, err
		}
	}
	if tx != nil {
		err = tx.Commit()
	}
	return s, err
}
func (p *browserPush) bind(ctx context.Context, db *sql.DB, dir string) error {
	p.db = db
	p.file = filepath.Join(dir, ".webpush.json")
	_, err := p.state(ctx, nil)
	return err
}
func (a *accounts) pushRegistration(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || r.Header.Get("X-Synaxis-Account") != "1" || a.role(r.Context(), token) != "owner" {
		w.WriteHeader(403)
		return
	}
	if a.push == nil {
		w.WriteHeader(204)
		return
	}
	var req struct {
		Action       string
		Subscription wp.Subscription
	}
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		w.WriteHeader(400)
		return
	}
	var update func(*pushState) error
	switch req.Action {
	case "status":
	case "clear":
		update = func(s *pushState) error { s.Devices = nil; return nil }
	case "enable", "disable":
		if !validSubscription(req.Subscription) {
			w.WriteHeader(400)
			return
		}
		update = func(s *pushState) error {
			keep := s.Devices[:0]
			for _, old := range s.Devices {
				if old.Endpoint != req.Subscription.Endpoint {
					keep = append(keep, old)
				}
			}
			s.Devices = keep
			if req.Action == "enable" {
				if len(keep) >= 12 {
					return errPushFull
				}
				s.Devices = append(keep, req.Subscription)
			}
			return nil
		}
	default:
		w.WriteHeader(400)
		return
	}
	s, err := a.push.state(r.Context(), update)
	if errors.Is(err, errPushFull) {
		w.WriteHeader(409)
		return
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	if update != nil {
		a.recordAccess("push-" + req.Action)
	}
	enabled := false
	for _, d := range s.Devices {
		if d == req.Subscription {
			enabled = true
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"key": s.Public, "enabled": enabled, "count": len(s.Devices)})
}
func (p *browserPush) send(ctx context.Context, kind, priority string) (bool, bool) {
	dest := map[string]string{"session.exit": "history", "project.budget": "projects", "host.pressure": "clients"}[kind]
	if dest == "" {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	s, err := p.state(ctx, nil)
	if err != nil {
		return false, true
	}
	type result struct {
		sub    wp.Subscription
		status int
	}
	results := make(chan result, len(s.Devices))
	for _, sub := range s.Devices {
		go func() {
			opts := wp.Options{HTTPClient: p.client, Subscriber: p.contact, TTL: 1800, Topic: "synaxis-" + dest, VAPIDPrivateKey: s.Private, VAPIDPublicKey: s.Public}
			if priority != "" {
				opts.Urgency = wp.Urgency(priority)
			}
			res, err := wp.SendNotificationWithContext(ctx, []byte(dest), &sub, &opts)
			code := 0
			if err == nil {
				code = res.StatusCode
				res.Body.Close()
			}
			results <- result{sub, code}
		}()
	}
	accepted, retry := false, false
	expired := map[wp.Subscription]bool{}
	for range s.Devices {
		r := <-results
		switch {
		case r.status >= 200 && r.status < 300:
			accepted = true
		case r.status == 404 || r.status == 410:
			expired[r.sub] = true
		case r.status == 0 || r.status == 429 || r.status >= 500:
			retry = true
		}
	}
	if len(expired) > 0 {
		_, _ = p.state(ctx, func(current *pushState) error {
			keep := current.Devices[:0]
			for _, d := range current.Devices {
				if !expired[d] {
					keep = append(keep, d)
				}
			}
			current.Devices = keep
			return nil
		})
	}
	return accepted, !accepted && retry
}
func defaultPush(contact string, sender *alertSender) (*alertSender, error) {
	if contact == "" {
		return sender, nil
	}
	u, err := url.Parse(contact)
	if sender != nil || err != nil || !strings.HasPrefix(contact, "https://") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return nil, errors.New("SYNAXIS_WEB_PUSH_CONTACT requires a public HTTPS contact URL and a single default notification channel")
	}
	p := newPushover("", "")
	p.push = &browserPush{contact: contact, client: p.client}
	return p, nil
}
