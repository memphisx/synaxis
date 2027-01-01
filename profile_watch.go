//go:build !controlplane

package main

import (
	"context"
	"path/filepath"
	"time"
)

type watchedProfile struct{ tool, name string }

// Called on inventory refresh under the agent lock. Do not run model discovery
// or request quota data on a timer. Only invoke the CLI's local status command.
func (a *agent) refreshSignIns(info *machineInfo, now time.Time) {
	if a.watched == nil {
		a.watched = map[watchedProfile]profileCheck{}
	}
	for k := range a.watched {
		if !info.Defaults[k.tool][k.name].WatchSignIn {
			delete(a.watched, k)
		}
	}
	if a.upgradingHarness() || a.updateDrain || a.loggingIn() || a.check != nil && a.check.State == "checking" {
		return
	}
	for _, tool := range []string{"Codex", "Claude Code", "Hermes"} {
		for _, name := range info.Profiles[tool] {
			if !info.Defaults[tool][name].WatchSignIn {
				continue
			}
			k := watchedProfile{tool, name}
			if now.Sub(a.watched[k].At) < 15*time.Minute {
				continue
			}
			provider := info.Defaults[tool][name].StatusProvider
			prev := a.check
			check := &profileCheck{Tool: tool, Profile: name, State: "checking", At: now}
			a.check = check
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				var expires time.Time
				var state string
				if k.tool == "Hermes" {
					state, expires = hermesSignIn(ctx, filepath.Join(a.root, k.tool, k.name), provider)
				} else {
					state = probeProfile(ctx, a.root, k.tool, k.name)
				}
				a.Lock()
				defer a.Unlock()
				if a.check == check {
					a.check = prev
					a.setWatched(k, state, time.Now().UTC(), expires)
					a.notify()
				}
			}()
			return
		}
	}
}

func (a *agent) setWatched(k watchedProfile, state string, at, expires time.Time) {
	old := a.watched[k]
	since := at
	if old.State == state && !old.Since.IsZero() {
		since = old.Since
	}
	a.watched[k] = profileCheck{Tool: k.tool, Profile: k.name, State: state, At: at, Since: since, Expires: expires}
}
func (a *agent) signIns(info *machineInfo) []profileCheck {
	var out []profileCheck
	for _, tool := range []string{"Codex", "Claude Code", "Hermes"} {
		for _, name := range info.Profiles[tool] {
			if check, ok := a.watched[watchedProfile{tool, name}]; ok && info.Defaults[tool][name].WatchSignIn {
				out = append(out, check)
			}
		}
	}
	return out
}
