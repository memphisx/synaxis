package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
)

// Older releases only accept 600000 iterations. Re-derive the owner password
// on enrollment so a stale replica cannot validate it without a second factor.
const factorIterations = 700000

type ownerFactor struct {
	Secret       string
	RecoveryHash []byte
	LastStep     uint64
}

func (f *ownerFactor) accept(code string, now time.Time) bool {
	step := uint64(now.Unix() / 30)
	// Accept one step of clock skew. Persist the actual matched step.
	for _, candidate := range []uint64{step, step - 1, step + 1} {
		if candidate > f.LastStep && len(code) == 6 && hotp.Validate(code, candidate, f.Secret) {
			f.LastStep = candidate
			return true
		}
	}
	return false
}
func (f *ownerFactor) recovery(code string) bool {
	digest := sha256.Sum256([]byte(code))
	return len(code) > 20 && subtle.ConstantTimeCompare(f.RecoveryHash, digest[:]) == 1
}

func (a *accounts) enrollment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || a.legacy != "" || r.Header.Get("X-Synaxis-Account") != "1" || a.role(r.Context(), token) != "owner" {
		w.WriteHeader(403)
		return
	}
	// Nothing is persisted until the owner confirms the current password
	// and proves possession of the new authenticator.
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Synaxis", AccountName: "Owner"})
	if err != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"uri": key.URL(), "secret": key.Secret(), "recovery": rand.Text()})
}
func (a *accounts) newFactor(secret, recovery, code string) *ownerFactor {
	raw, err := base32.StdEncoding.DecodeString(secret)
	if err != nil || len(raw) != 20 || len(recovery) != 26 || strings.TrimSpace(recovery) != recovery {
		return nil
	}
	digest := sha256.Sum256([]byte(recovery))
	f := &ownerFactor{Secret: secret, RecoveryHash: digest[:]}
	if !f.accept(code, a.factorTime()) {
		return nil
	}
	return f
}

// File writers share editMu. PostgreSQL uses a compare-and-swap so concurrent
// requests on different replicas cannot consume the same code.
func (a *accounts) consumeFactor(ctx context.Context, u *operatorAccount, code, password string) int {
	a.editMu.Lock()
	defer a.editMu.Unlock()
	before, _ := json.Marshal(u)
	if a.db == nil {
		current, err := a.read(ctx)
		if err != nil {
			return 503
		}
		if current == nil || current.Salt != u.Salt || current.Factor == nil {
			return 401
		}
		*u = *current
	}
	if password != "" && u.Factor.recovery(code) {
		u.Factor = nil
		u.Iterations = 600000
		u.Salt = rand.Text()
		hash, err := u.derive(password)
		if err != nil {
			return 503
		}
		u.Hash = hash
		status := a.replaceOwner(ctx, before, u)
		if status == 200 {
			a.recordAccess("recovery")
		}
		return status
	}
	if !u.Factor.accept(code, a.factorTime()) {
		return 401
	}
	if a.db == nil {
		if saveJSON(a.path, u) != nil {
			return 503
		}
	} else {
		after, _ := json.Marshal(u)
		result, err := a.db.ExecContext(ctx, "UPDATE synaxis_operator SET account=$1 WHERE singleton AND account=$2", after, before)
		if err != nil {
			return 503
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return 401
		}
	}
	return 200
}

func (a *accounts) factorTime() time.Time {
	if a.factorClock != nil {
		return a.factorClock()
	}
	return time.Now()
}
