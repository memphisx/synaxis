package main

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"
)

type pushReceipt struct {
	At                     time.Time
	Device, Event, Outcome string
}

func deviceRef(d wp.Subscription) string {
	hash := sha256.Sum256([]byte(d.Endpoint))
	return hex.EncodeToString(hash[:8])
}
func (r pushReceipt) valid() bool {
	_, err := hex.DecodeString(r.Device)
	return err == nil && len(r.Device) == 16 && !r.At.IsZero() && slices.Contains([]string{"Watched exit", "Project budget", "Resource warning"}, r.Event) && slices.Contains([]string{"Accepted", "Expired", "Failed", "Temporarily unavailable"}, r.Outcome)
}

type pushState struct {
	Receipts        []pushReceipt `json:",omitempty"`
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
	if err != nil || len(s.Devices) > 12 || len(s.Receipts) > 48 || slices.ContainsFunc(s.Receipts, func(r pushReceipt) bool { return !r.valid() }) {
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
		Action, Device string
		Subscription   wp.Subscription
	}
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		w.WriteHeader(400)
		return
	}
	var update func(*pushState) error
	switch req.Action {
	case "status":
	case "remove":
		if len(req.Device) != 16 {
			w.WriteHeader(400)
			return
		}
		update = func(s *pushState) error {
			s.Devices = slices.DeleteFunc(s.Devices, func(d wp.Subscription) bool { return deviceRef(d) == req.Device })
			return nil
		}
	case "forget":
		update = func(s *pushState) error { s.Receipts = nil; return nil }
	case "clear":
		update = func(s *pushState) error { s.Devices = nil; s.Receipts = nil; return nil }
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
	devices := []string{}
	here := ""
	for _, d := range s.Devices {
		devices = append(devices, deviceRef(d))
		if d == req.Subscription {
			enabled = true
			here = deviceRef(d)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"key": s.Public, "enabled": enabled, "count": len(s.Devices), "devices": devices, "here": here, "receipts": s.Receipts})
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
	outcomes := map[wp.Subscription]string{}
	for range s.Devices {
		r := <-results
		switch {
		case r.status >= 200 && r.status < 300:
			accepted = true
			outcomes[r.sub] = "Accepted"
		case r.status == 404 || r.status == 410:
			outcomes[r.sub] = "Expired"
		case r.status == 0 || r.status == 429 || r.status >= 500:
			retry = true
			outcomes[r.sub] = "Temporarily unavailable"
		default:
			outcomes[r.sub] = "Failed"
		}
	}
	if len(outcomes) > 0 {
		persist, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_, err = p.state(persist, func(current *pushState) error {
			keep := current.Devices[:0]
			var added []pushReceipt
			event := map[string]string{"session.exit": "Watched exit", "project.budget": "Project budget", "host.pressure": "Resource warning"}[kind]
			now := time.Now().UTC()
			for _, d := range current.Devices {
				if outcome := outcomes[d]; outcome != "" {
					added = append(added, pushReceipt{At: now, Device: deviceRef(d), Event: event, Outcome: outcome})
					if outcome == "Expired" {
						continue
					}
				}
				keep = append(keep, d)
			}
			current.Devices = keep
			all := append(added, current.Receipts...)
			current.Receipts = all[:min(48, len(all))]
			return nil
		})
		if err != nil {
			log.Print("Unable to save Web Push delivery history")
		}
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
