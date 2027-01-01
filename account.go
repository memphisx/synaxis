package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type operatorAccount struct {
	Factor     *ownerFactor `json:",omitempty"`
	Members    []member     `json:",omitempty"`
	Username   string
	Salt       string
	Hash       []byte
	Iterations int
}

func (u operatorAccount) derive(password string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte(u.Salt), u.Iterations, 32)
}

type accounts struct {
	phones      map[[32]byte]phoneGrant
	mobile      map[[32]byte][32]byte
	auditMu     sync.Mutex
	push        *browserPush
	factorClock func() time.Time
	sso         *ownerSSO
	editMu      sync.Mutex
	db          *sql.DB
	path        string
	legacy      string
	mu          sync.Mutex
	sessions    map[[32]byte]time.Time
	attempts    *rate.Limiter
	hashing     chan struct{}
}

func newAccounts(db *sql.DB, dir, legacy string) *accounts {
	return &accounts{db: db, path: filepath.Join(dir, ".operator.json"), legacy: legacy,
		sessions: make(map[[32]byte]time.Time), attempts: rate.NewLimiter(rate.Every(2*time.Second), 10), hashing: make(chan struct{}, 2)}
}

// A missing deployment key must not reopen setup on an existing installation.
func (a *accounts) prepare(ctx context.Context) error {
	required := errors.New("existing installation requires SYNAXIS_ADMIN until its account is created")
	if a.db != nil {
		if a.legacy != "" {
			_, err := a.db.ExecContext(ctx, "UPDATE synaxis_operator SET protected=true WHERE singleton AND NOT protected")
			return err
		}
		var locked bool
		if err := a.db.QueryRowContext(ctx, "SELECT protected AND account IS NULL FROM synaxis_operator WHERE singleton").Scan(&locked); err != nil {
			return err
		}
		if locked {
			return required
		}
		return nil
	}
	dir := filepath.Dir(a.path)
	marker := filepath.Join(dir, ".setup-pending")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if a.legacy != "" {
		if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return os.WriteFile(filepath.Join(dir, ".key-protected"), nil, 0600)
	}
	if u, err := a.read(ctx); err != nil || u != nil {
		return err
	}
	if _, err := os.Stat(marker); err == nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") || entry.Name() == ".key-protected" {
			return required
		}
	}
	return os.WriteFile(marker, nil, 0600)
}

func (u operatorAccount) validRecord() bool {
	return u.Username != "" && len(u.Hash) == 32 && u.Salt != "" && (u.Factor == nil && u.Iterations == 600000 || u.Factor != nil && u.Iterations == factorIterations && len(u.Factor.Secret) == 32 && len(u.Factor.RecoveryHash) == 32)
}
func (a *accounts) read(ctx context.Context) (*operatorAccount, error) {
	var data []byte
	var err error
	if a.db != nil {
		err = a.db.QueryRowContext(ctx, "SELECT account FROM synaxis_operator WHERE singleton").Scan(&data)
		if err == nil && data == nil {
			return nil, nil
		}
	} else {
		data, err = os.ReadFile(a.path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	var u operatorAccount
	if json.Unmarshal(data, &u) != nil || !u.validRecord() {
		return nil, errors.New("invalid account record")
	}
	return &u, nil
}

// Never overwrite an existing account, even if another replica won the race.
func (a *accounts) create(ctx context.Context, u operatorAccount) (bool, error) {
	data, err := json.Marshal(u)
	if err != nil {
		return false, err
	}
	if a.db != nil {
		res, err := a.db.ExecContext(ctx, "UPDATE synaxis_operator SET account=$1 WHERE singleton AND account IS NULL AND (NOT protected OR $2)", data, a.legacy != "")
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		return n == 1, err
	}
	f, err := os.CreateTemp(filepath.Dir(a.path), ".setup-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return false, err
	}
	err = os.Link(f.Name(), a.path)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err == nil {
		_ = os.Remove(filepath.Join(filepath.Dir(a.path), ".setup-pending"))
	}
	return err == nil, err
}

const sessionLifetime = 12 * time.Hour

func (a *accounts) issue(ctx context.Context, memberID string) (string, error) {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	if memberID != "" {
		token = memberID + "." + token
	}
	digest := sha256.Sum256([]byte(token))
	if a.db != nil {
		_, err := a.db.ExecContext(ctx, `WITH cleanup AS (DELETE FROM synaxis_logins WHERE expires<=now())
    INSERT INTO synaxis_logins(digest,expires) VALUES($1,now()+interval '12 hours')`, digest[:])
		return token, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, until := range a.sessions {
		if !now.Before(until) {
			delete(a.sessions, k)
			delete(a.phones, k)
		}
	}
	a.sessions[digest] = now.Add(sessionLifetime)
	return token, nil
}

func (a *accounts) session(ctx context.Context, token string, revoke bool) bool {
	if len(token) != 43 && (len(token) > 128 || !strings.Contains(token, ".")) {
		return false
	}
	return a.sessionDigest(ctx, sha256.Sum256([]byte(token)), revoke)
}
func (a *accounts) sessionDigest(ctx context.Context, digest [32]byte, revoke bool) bool {
	if a.db != nil {
		if revoke {
			_, err := a.db.ExecContext(ctx, "DELETE FROM synaxis_logins WHERE digest=$1", digest[:])
			return err == nil
		}
		var ok bool
		return a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM synaxis_logins WHERE digest=$1 AND expires>now())", digest[:]).Scan(&ok) == nil && ok
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	expiry := a.sessions[digest]
	if revoke {
		delete(a.sessions, digest)
		delete(a.phones, digest)
	}
	return time.Now().Before(expiry)
}

type accountContext struct{}

func (a *accounts) routes(next http.Handler, internal string) http.Handler {
	mux := http.NewServeMux()
	if a.sso != nil {
		mux.HandleFunc("GET /auth/oidc/start", a.oidcLogin)
		mux.HandleFunc("GET /auth/oidc/callback", a.oidcLogin)
		mux.HandleFunc("POST /auth/oidc/finish", a.oidcLogin)
	}
	mux.HandleFunc("GET /auth/access", a.accessLog)
	mux.HandleFunc("POST /auth/access", a.accessLog)
	mux.HandleFunc("POST /auth/phone-code", a.phone)
	mux.HandleFunc("POST /auth/phone-connect", a.phone)
	mux.HandleFunc("POST /auth/mobile-alerts", a.mobileSubscription)
	mux.HandleFunc("GET /mobile-alerts", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !a.mobileAllowed(r.Context(), key) {
			w.WriteHeader(401)
			return
		}
		req := r.Clone(r.Context())
		req.Header.Set("Authorization", "Bearer "+internal)
		next.ServeHTTP(w, req)
	})
	mux.HandleFunc("POST /auth/push", a.pushRegistration)
	mux.HandleFunc("POST /auth/enrollment", a.enrollment)
	mux.HandleFunc("POST /auth/password", a.changePassword)
	mux.HandleFunc("/auth/members", a.manage(internal))
	mux.HandleFunc("/auth/files/{project}", a.projectFiles(internal))
	mux.HandleFunc("GET /auth/diagnostics", a.diagnostics(internal))
	mux.HandleFunc("GET /auth/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		u, err := a.read(r.Context())
		if err != nil {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(map[string]bool{"setup": u == nil, "legacy": a.legacy != "", "factor": u != nil && u.Factor != nil, "oidc": a.sso != nil && u != nil && u.Factor == nil && a.legacy == "" && strings.EqualFold("https://"+r.Host, a.sso.origin)})
	})
	mux.HandleFunc("POST /auth/setup", a.authenticate)
	mux.HandleFunc("POST /auth/login", a.authenticate)
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			a.session(r.Context(), token, true)
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/events":
			r = r.WithContext(context.WithValue(r.Context(), accountContext{}, a))
		case "/tasks", "/history", "/api":
			if !authorized(r, internal) {
				if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
					role, username := a.identity(r.Context(), token)
					if role == "" {
						role = a.serviceRole(r.Context(), token)
					}
					if role == "" {
						w.WriteHeader(401)
						return
					}
					if !restrictRequest(r, role) {
						w.WriteHeader(403)
						return
					}
					r = r.Clone(context.WithValue(r.Context(), reviewerContext{}, username))
					r.Header.Set("Authorization", "Bearer "+internal)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
	return mux
}

func (a *accounts) authenticate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	content, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if content != "application/json" || r.Header.Get("X-Synaxis-Account") != "1" {
		w.WriteHeader(403)
		return
	}
	var input struct{ Username, Password, Code string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if input.Username == "" || len(input.Username) > 128 || len(input.Password) > 1024 || len([]rune(strings.TrimSpace(input.Password))) < 12 {
		w.WriteHeader(400)
		return
	}
	ctx := r.Context()
	memberID, role := "", "owner"
	setup := r.URL.Path == "/auth/setup"
	if setup && a.legacy != "" && !authorized(r, a.legacy) {
		w.WriteHeader(401)
		return
	}
	if !a.attempts.Allow() {
		w.WriteHeader(429)
		return
	}
	select {
	case a.hashing <- struct{}{}:
		defer func() { <-a.hashing }()
	default:
		w.WriteHeader(429)
		return
	}
	u, err := a.read(ctx)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	if setup {
		if u != nil {
			w.WriteHeader(409)
			return
		}
		u = &operatorAccount{Username: input.Username, Salt: rand.Text(), Iterations: 600000}
		u.Hash, err = u.derive(input.Password)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		created, err := a.create(ctx, *u)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if !created {
			w.WriteHeader(409)
			return
		}
	} else {
		if u == nil {
			w.WriteHeader(409)
			return
		}
		for _, m := range u.Members {
			if m.Username == input.Username {
				if m.ID == "" || (m.Role != "viewer" && m.Role != "reviewer") {
					w.WriteHeader(401)
					return
				}
				memberID, role = m.ID, m.Role
				u = &operatorAccount{Username: m.Username, Hash: m.Hash, Salt: m.Salt, Iterations: 600000}
				break
			}
		}
		hash, err := u.derive(input.Password)
		if err != nil || subtle.ConstantTimeCompare(hash, u.Hash) != 1 || input.Username != u.Username {
			a.recordAccess("denied")
			w.WriteHeader(401)
			return
		}
	}
	if u.Factor != nil {
		if input.Code == "" {
			w.WriteHeader(428)
			return
		}
		if status := a.consumeFactor(ctx, u, strings.TrimSpace(input.Code), input.Password); status != 200 {
			if status == 401 {
				a.recordAccess("denied")
			}
			w.WriteHeader(status)
			return
		}
	}
	token, err := a.issue(ctx, memberID)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	// A concurrent rotation may have committed after the password check
	// but before issue. Never return a token issued using stale credentials.
	if role == "owner" {
		current, err := a.read(ctx)
		if err != nil || current == nil || current.Salt != u.Salt {
			a.session(ctx, token, true)
			w.WriteHeader(401)
			return
		}
	}
	if setup {
		a.recordAccess("setup")
	} else {
		a.recordAccess(role)
	}
	json.NewEncoder(w).Encode(map[string]string{"token": token, "role": role})
}
