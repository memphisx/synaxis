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
	TimeoutMinutes                     int `json:",omitempty"`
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
	path   string
	scope  []byte
	cipher cipher.AEAD
}

func openRecovery(dir, keyPath, client, server string) (*recoveryStore, error) {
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
	return &recoveryStore{policy, filepath.Join(dir, "resume-"+client+".json"), []byte("synaxis/resume/1\x00" + client + "\x00" + strings.TrimRight(server, "/")), aead}, nil
}

func (a *agent) restore() error {
	store := a.recovery
	if store == nil {
		return nil
	}
	raw, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var blob []byte
	if json.Unmarshal(raw, &blob) != nil {
		return errors.New("invalid recovery envelope")
	}
	plain, err := store.cipher.Open(nil, nil, blob, store.scope)
	if err != nil {
		return fmt.Errorf("cannot open recovery data for this client and server: %w", err)
	}
	var rows []checkpoint
	if json.Unmarshal(plain, &rows) != nil || len(rows) > 12 {
		return errors.New("invalid recovery records")
	}
	for _, r := range store.retain(rows) {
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
		a.jobs = append(a.jobs, &proc{thread: r.Thread, saved: r.Saved, Session: &Session{TimeoutMinutes: r.TimeoutMinutes, ID: r.ID, Tool: r.Tool, Profile: r.Profile, WorkDir: r.WorkDir, Limits: r.Limits, OneShot: &r.Options, Status: "exited", CanContinue: true, HermesStream: r.Tool == "Hermes", Recovered: true, Usage: r.Usage}})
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
		if !p.CanContinue || p.OneShot == nil {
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
		rows = append(rows, checkpoint{p.TimeoutMinutes, p.ID, p.Tool, p.Profile, dir, p.thread, *p.OneShot, p.Limits, p.Usage, p.saved})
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
