//go:build !controlplane

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"time"
)

// A release tag alone cannot identify the running build. Resolve its commit
// separately and compare it with the revision embedded in the staged client.
func (r clientRelease) revision(ctx context.Context) (string, error) {
	body, err := releaseGet(ctx, "https://api.github.com/repos/memphisx/synaxis/commits/"+r.Tag)
	if err != nil {
		return "", err
	}
	defer body.Close()
	var ref struct{ SHA string }
	if json.NewDecoder(body).Decode(&ref) != nil || !revisionPattern.MatchString(ref.SHA) {
		return "", errors.New("cannot establish the release revision")
	}
	return ref.SHA, nil
}

func (s clientService) policy() string {
	data, _ := os.ReadFile(filepath.Join(s.updateDir(), "policy"))
	var v string
	if json.Unmarshal(data, &v) == nil && (v == "managed" || v == "automatic") {
		return v
	}
	return "manual"
}
func (s clientService) configureUpdates(args []string) error {
	if s.name == "" {
		return errors.New("install the client service first")
	}
	if len(args) == 0 {
		fmt.Println(s.policy())
		return nil
	}
	if len(args) != 1 || args[0] != "manual" && args[0] != "managed" && args[0] != "automatic" {
		return errors.New("use synaxis update policy manual|managed|automatic")
	}
	if err := os.MkdirAll(s.updateDir(), 0700); err != nil {
		return err
	}
	return saveJSON(filepath.Join(s.updateDir(), "policy"), args[0])
}
func (s clientService) launchUpdater(tag string, automatic bool) error {
	if !stableTag.MatchString(tag) || s.policy() == "manual" || !revisionPattern.MatchString(buildRevision) {
		return errors.New("managed updates disabled")
	}
	label := "org.synaxis.updater." + rand.Text()
	mode := "managed"
	if automatic {
		mode = "scheduled"
	}
	args := []string{s.exe, "update", mode, "--version", tag, "--when-idle"}
	cmd := exec.Command("systemd-run", append([]string{"--user", "--collect", "--unit=" + label, "--"}, args...)...)
	if s.platform == "darwin" {
		cmd = exec.Command("launchctl", append([]string{"submit", "-l", label, "--"}, args...)...)
	}
	return cmd.Run()
}

func (a *agent) releaseMonitor(ctx context.Context, s clientService, commands <-chan string) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	var state updateStatus
	var next, started time.Time
	var attempted string
	attemptPath := filepath.Join(s.updateDir(), "attempt")
	if raw, e := os.ReadFile(attemptPath); e == nil {
		_ = json.Unmarshal(raw, &attempted)
	}
	for {
		action := ""
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case action = <-commands:
		}
		state.Policy = s.policy()
		state.Development = clientChannel != "stable" || !revisionPattern.MatchString(buildRevision)
		state.History = s.events()
		now := time.Now()
		if state.Pending && (!started.IsZero() && now.Sub(started) > 3*time.Minute || len(state.History) > 0 && state.History[0].At.After(started)) {
			state.Pending = false
		}
		a.Lock()
		connected := a.connected
		state.Draining = a.updateDrain
		inWindow := a.capacity != nil && a.capacity.Maintenance != nil && !now.Before(a.capacity.Maintenance.Start) && now.Before(a.capacity.Maintenance.End)
		a.Unlock()
		if state.Policy == "manual" || state.Development {
			state.Available, state.Target, state.Problem = "", "", ""
			next = time.Time{}
		} else if connected && !state.Pending && !state.Draining {
			if action == "check" || now.After(next) {
				next = now.Add(6 * time.Hour)
				r, err := lookupRelease(ctx, "")
				var revision string
				if err == nil {
					revision, err = r.revision(ctx)
				}
				state.Checked = now.UTC()
				state.Available, state.Target, state.Problem = "", "", ""
				if err != nil {
					state.Latest = ""
					state.Problem = "Release check failed"
				} else {
					state.Latest = r.Tag
					if revision != buildRevision {
						state.Available, state.Target = r.Tag, revision
					}
				}
			}
			auto := state.Policy == "automatic" && inWindow && attempted != state.Available
			if state.Available != "" && (auto || action == "install:"+state.Available) {
				attempted = state.Available
				started = time.Now()
				if err := saveJSON(attemptPath, attempted); err != nil {
					state.Problem = "Cannot persist update request"
				} else if err := s.launchUpdater(state.Available, auto); err != nil {
					state.Problem = "Cannot start the service updater"
				} else {
					state.Pending = true
					state.Problem = ""
				}
			}
		}
		published := state
		a.Lock()
		a.updates = &published
		a.Unlock()
	}
}
func (a *agent) queueUpdate(c Command) {
	if a.updates == nil || !a.updates.accepts(c.Operation) {
		return
	}
	select {
	case a.updateActions <- c.Operation:
	default:
	}
}
func (s clientService) checkManaged(tag string) error {
	if s.name == "" || s.policy() == "manual" || !stableTag.MatchString(tag) {
		return errors.New("not approved for managed updates")
	}
	return nil
}

func (s clientService) windowEnd(now time.Time) (time.Time, error) {
	a := agent{capacityPath: filepath.Join(s.home, ".synaxis", "capacity-"+s.name+".json")}
	if s.policy() != "automatic" || a.loadCapacity() != nil || a.capacity.Maintenance == nil || now.Before(a.capacity.Maintenance.Start) || !now.Before(a.capacity.Maintenance.End) {
		return time.Time{}, errors.New("outside the client maintenance window")
	}
	return a.capacity.Maintenance.End, nil
}
