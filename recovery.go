//go:build !controlplane

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Explicit allowlist. Never include a Command, raw Session, or process environment.
type checkpoint struct {
	BranchedFrom                       string              `json:",omitempty"`
	APIContext                         []apiMessage        `json:",omitempty"`
	APIProfile                         string              `json:",omitempty"`
	Transcript                         *turnArchive        `json:",omitempty"`
	Interrupted                        bool                `json:",omitempty"`
	ReadOnly                           bool                `json:",omitempty"`
	Parent                             string              `json:",omitempty"`
	Output                             []byte              `json:",omitempty"`
	Offset                             int64               `json:",omitempty"`
	Decision                           *permissionDecision `json:",omitempty"`
	TimeoutMinutes                     int                 `json:",omitempty"`
	ID, Tool, Profile, WorkDir, Thread string
	Options                            runOptions
	Limits                             Limits
	Usage                              *runUsage
	Saved                              time.Time
}
type recoveryPolicy struct {
	age   time.Duration
	limit int
}

func readRecoveryPolicy() (recoveryPolicy, error) {
	policy := recoveryPolicy{7 * 24 * time.Hour, 12}
	if v := os.Getenv("SYNAXIS_RESUME_MAX_AGE"); v != "" {
		age, err := time.ParseDuration(v)
		if err != nil || age < time.Minute || age > 30*24*time.Hour {
			return policy, errors.New("SYNAXIS_RESUME_MAX_AGE must be 1m to 720h")
		}
		policy.age = age
	}
	if v := os.Getenv("SYNAXIS_RESUME_LIMIT"); v != "" {
		limit, err := strconv.Atoi(v)
		if err != nil || limit < 1 || limit > 12 {
			return policy, errors.New("SYNAXIS_RESUME_LIMIT must be 1 to 12")
		}
		policy.limit = limit
	}
	return policy, nil
}
func (policy recoveryPolicy) retain(rows []checkpoint) []checkpoint {
	now := time.Now()
	rows = slices.DeleteFunc(rows, func(c checkpoint) bool { return now.Sub(c.Saved) > policy.age || c.Saved.After(now.Add(time.Minute)) })
	slices.SortStableFunc(rows, func(a, b checkpoint) int { return a.Saved.Compare(b.Saved) })
	return rows[max(0, len(rows)-policy.limit):]
}

type recoveryStore struct {
	recoveryPolicy
	path     string
	scope    []byte
	cipher   cipher.AEAD
	record   bool
	extended bool
}

func validateTranscript(keyPath string) error {
	if os.Getenv("SYNAXIS_CHAT_HISTORY") == "1" && os.Getenv("SYNAXIS_RESUME_TRANSCRIPT") != "1" {
		return errors.New("SYNAXIS_CHAT_HISTORY requires SYNAXIS_RESUME_TRANSCRIPT=1")
	}
	switch os.Getenv("SYNAXIS_RESUME_TRANSCRIPT") {
	case "", "0":
		return nil
	case "1":
		if keyPath == "" {
			return errors.New("SYNAXIS_RESUME_TRANSCRIPT requires SYNAXIS_RESUME_KEY_FILE")
		}
		return nil
	default:
		return errors.New("use SYNAXIS_RESUME_TRANSCRIPT=0 or 1")
	}
}

func openRecovery(dir, keyPath, client, server string) (*recoveryStore, error) {
	if err := validateTranscript(keyPath); err != nil {
		return nil, err
	}
	if keyPath == "" {
		return nil, nil
	}
	policy, err := readRecoveryPolicy()
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(keyPath) {
		return nil, errors.New("SYNAXIS_RESUME_KEY_FILE requires an absolute path")
	}
	info, err := os.Lstat(keyPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 128 {
		return nil, errors.New("expected a private recovery key file (mode 0600)")
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("expected a 32-byte hex recovery key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	extended := os.Getenv("SYNAXIS_RESUME_TRANSCRIPT") == "1"
	return &recoveryStore{policy, filepath.Join(dir, "resume-"+client+".json"), []byte("synaxis/resume/1\x00" + client + "\x00" + strings.TrimRight(server, "/")), aead, extended || os.Getenv("SYNAXIS_RESUME_RECORDING") == "1", extended}, nil
}

func (a *agent) restore() error {
	store := a.recovery
	if store == nil {
		return nil
	}
	rows, err := store.read()
	if err != nil || rows == nil {
		return err
	}
	for _, r := range rows {
		if r.TimeoutMinutes < 0 || r.TimeoutMinutes > maxRunMinutes || !valid.MatchString(r.ID) || !valid.MatchString(r.Profile) || !slices.Contains(a.tools, r.Tool) || !r.Options.valid(r.Tool) || !validThread(r.Tool, r.Thread) || !r.Limits.validFor(a.mode) || (r.Tool == "Hermes" && !a.hermes.resume) {
			continue
		}
		if !validWorkspace(r.WorkDir) || r.WorkDir == "" {
			continue
		}
		dir := filepath.Join(a.root, r.Tool, r.Profile)
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if r.ReadOnly && !store.record {
			continue
		}
		session := &Session{BranchedFrom: r.BranchedFrom, TimeoutMinutes: r.TimeoutMinutes, ID: r.ID, Tool: r.Tool, Profile: r.Profile, WorkDir: r.WorkDir, Limits: r.Limits, OneShot: &r.Options, Status: "exited", CanContinue: !r.ReadOnly, HermesStream: r.Tool == "Hermes", Recovered: true, Usage: r.Usage}
		if r.Interrupted {
			session.Status = "interrupted"
		}
		if store.record && len(r.Output) <= 32768 && r.Offset >= 0 && r.Offset <= 1<<60 {
			session.Output, session.Offset, session.Parent, session.LastPermission = r.Output, r.Offset, r.Parent, r.Decision
		}
		if r.Tool == "Synaxis" {
			cfg, ok := a.apiProfiles[r.Profile]
			if !ok || !store.extended || r.Interrupted || len(r.APIContext) == 0 || len(r.APIContext) > 12 || r.APIProfile != cfg.identity() {
				continue
			}
		}
		if !store.extended {
			r.Transcript = nil
		}
		a.jobs = append(a.jobs, &proc{messages: r.APIContext, archive: r.Transcript, thread: r.Thread, saved: r.Saved, Session: session})
	}
	return a.persistRecovery()
}

// Hold the agent lock so an older update cannot overwrite a consumed parent.
func (a *agent) persistRecovery() error {
	store := a.recovery
	if store == nil {
		return nil
	}
	rows := []checkpoint{}
	for _, p := range a.jobs {
		inFlight := p.Status == "running" && !p.saved.IsZero()
		if p.OneShot == nil || p.saved.IsZero() || !validThread(p.Tool, p.thread) || (!inFlight && !p.CanContinue && !store.record) {
			continue
		}
		dir := p.WorkDir
		if dir == "" {
			var err error
			dir, err = os.Getwd()
			if err != nil {
				return err
			}
		}
		r := checkpoint{BranchedFrom: p.BranchedFrom, TimeoutMinutes: p.TimeoutMinutes, ID: p.ID, Tool: p.Tool, Profile: p.Profile, WorkDir: dir, Thread: p.thread, Options: *p.OneShot, Limits: p.Limits, Usage: p.Usage, Saved: p.saved, Interrupted: inFlight || p.Status == "interrupted", ReadOnly: !inFlight && !p.CanContinue}
		if p.Tool == "Synaxis" {
			if !store.extended || p.Status != "exited" || len(p.messages) == 0 {
				continue
			}
			r.APIContext = p.messages
			r.APIProfile = a.apiProfiles[p.Profile].identity()
		}
		if store.extended && store.record {
			r.Transcript = p.archive
		}
		if store.record {
			r.Output, r.Offset, r.Parent, r.Decision = p.Output, p.Offset, p.Parent, p.LastPermission
		}
		rows = append(rows, r)
	}
	plain, err := json.Marshal(store.retain(rows))
	if err != nil {
		return err
	}
	return saveJSON(store.path, store.cipher.Seal(nil, nil, plain, store.scope))
}
func (a *agent) checkpoint() {
	err := a.persistRecovery()
	a.recoveryError = err != nil
	if err != nil {
		log.Printf("saving conversation recovery: %v", err)
	}
}

func (store *recoveryStore) read() ([]checkpoint, error) {
	raw, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var blob []byte
	if json.Unmarshal(raw, &blob) != nil {
		return nil, errors.New("invalid recovery envelope")
	}
	plain, err := store.cipher.Open(nil, nil, blob, store.scope)
	if err != nil {
		return nil, fmt.Errorf("cannot open recovery data for this client and server: %w", err)
	}
	var rows []checkpoint
	if json.Unmarshal(plain, &rows) != nil || len(rows) > 12 {
		return nil, errors.New("invalid recovery records")
	}
	return store.retain(rows), nil
}
