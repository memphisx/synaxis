//go:build !controlplane

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const updateUsage = "synaxis update [check|rollback|history] [--version vX.Y.Z | --local FILE | --build] [--when-idle] [--bootstrap] [--switch-to-release]"

func (s clientService) events() []updateEvent {
	var events []updateEvent
	data, _ := os.ReadFile(filepath.Join(s.updateDir(), "history"))
	_ = json.Unmarshal(data, &events)
	return events
}
func (s clientService) recordUpdate(from, to, result string) {
	events := append([]updateEvent{{time.Now().UTC(), from, to, result}}, s.events()...)
	if err := saveJSON(filepath.Join(s.updateDir(), "history"), events[:min(20, len(events))]); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save update history:", err)
	}
}
func updateCommand(args []string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	mode := "install"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		mode, args = args[0], args[1:]
	}
	if mode == "policy" {
		s, err := installedService()
		if err != nil {
			return err
		}
		return s.configureUpdates(args)
	}
	opts := flag.NewFlagSet("update", flag.ContinueOnError)
	local := opts.String("local", "", "trusted locally compiled client")
	tag := opts.String("version", "", "stable release tag")
	build := opts.Bool("build", false, "compile this checkout")
	wait := opts.Bool("when-idle", false, "drain and wait for active sessions")
	bootstrap := opts.Bool("bootstrap", false, "first upgrade only: operator has verified the legacy client is drained")
	release := opts.Bool("switch-to-release", false, "replace a development build with a published release")
	if err := opts.Parse(args); err != nil {
		return err
	}
	if opts.NArg() != 0 || *build && *local != "" || (*local != "" || *build) && *tag != "" || *bootstrap && *wait {
		return errors.New(updateUsage)
	}
	s, err := installedService()
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if s.exe == "" {
		s.exe, err = os.Executable()
		if err != nil {
			return err
		}
	}
	if mode == "restart" && s.name == "" {
		return errors.New("no managed client service installed")
	}
	if mode == "history" {
		for _, e := range s.events() {
			fmt.Printf("%s  %s → %s  %s\n", e.At.Format(time.RFC3339), e.From, e.To, e.Result)
		}
		return nil
	}
	old, err := candidateVersion(ctx, s.exe)
	if err != nil {
		return fmt.Errorf("installed client: %w", err)
	}
	if mode == "check" {
		key, e := publisherKey()
		if e != nil {
			return e
		}
		if key == nil {
			fmt.Println("Verification: published archive digest only")
		} else {
			fmt.Println("Verification: pinned publisher signature required")
		}
		r, err := lookupRelease(ctx, *tag)
		if err != nil {
			return err
		}
		rev, err := r.revision(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Installed %s (%s)\nPublished %s (%s)\n", old, s.exe, r.Tag, rev)
		if rev == old {
			fmt.Println("Up to date")
		}
		return nil
	}
	isRelease := revisionPattern.MatchString(old) && stableClient(ctx, s.exe)
	scheduled := mode == "scheduled"
	managed := mode == "managed" || scheduled
	if scheduled {
		end, err := s.windowEnd(time.Now())
		if err != nil {
			return err
		}
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, end)
		defer stop()
	}
	if managed {
		if *local != "" || *build || *bootstrap || *release || !isRelease {
			return errors.New("managed updates require a release build")
		}
		if err := s.checkManaged(*tag); err != nil {
			return err
		}
		mode = "install"
	}
	if mode != "install" && mode != "rollback" && mode != "restart" {
		return errors.New(updateUsage)
	}
	if mode != "install" && (*build || *local != "" || *tag != "" || *release) {
		return errors.New(updateUsage)
	}
	if mode == "install" && !*build && *local == "" && !isRelease && !*release {
		return errors.New("development client protected; use --build, --local or explicitly --switch-to-release")
	}
	guard := func() error {
		if managed && s.policy() == "manual" {
			return errors.New("managed updates disabled")
		}
		if scheduled {
			_, e := s.windowEnd(time.Now())
			return e
		}
		return nil
	}
	return s.performUpdate(ctx, mode, old, *wait, *bootstrap, guard, func(dst string) error {
		switch {
		case mode == "rollback":
			return copyCandidate(s.exe+".previous", dst)
		case *build:
			return buildCandidate(ctx, dst)
		case *local != "":
			return copyCandidate(*local, dst)
		default:
			r, err := lookupRelease(ctx, *tag)
			if err != nil {
				return err
			}
			if managed && s.policy() == "manual" {
				return errors.New("updates disabled")
			}
			rev, err := r.revision(ctx)
			if err != nil {
				return err
			}
			if rev == old && isRelease {
				return errCurrent
			}
			fmt.Println("Verifying", r.Tag, r.archive())
			if err = r.download(ctx, dst); err != nil {
				return err
			}
			if err = os.Chmod(dst, 0755); err != nil {
				return err
			}
			if actual, e := candidateVersion(ctx, dst); e != nil || actual != rev || !stableClient(ctx, dst) {
				return errors.New("release revision mismatch")
			}
			return nil
		}
	})
}
func (s clientService) performUpdate(ctx context.Context, mode, old string, wait, bootstrap bool, guard func() error, stage func(string) error) (err error) {
	dir := s.updateDir()
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := updateLock(filepath.Join(dir, "lock"))
	if err != nil {
		return fmt.Errorf("cannot acquire update lock: %w", err)
	}
	defer lock.Close()
	next := old
	result := "failed"
	defer func() {
		if err == nil {
			result = "successful"
		}
		s.recordUpdate(old, next, result)
	}()
	tmp, err := os.MkdirTemp(filepath.Dir(s.exe), ".synaxis-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dst := filepath.Join(tmp, "synaxis")
	if mode != "restart" {
		if err = stage(dst); errors.Is(err, errCurrent) {
			next = old
			fmt.Println("Already up to date")
			return nil
		} else if err != nil {
			return err
		}
		if err = os.Chmod(dst, 0755); err != nil {
			return err
		}
		next, err = candidateVersion(ctx, dst)
		if err != nil {
			return err
		}
		fmt.Println("Staged", next)
	}
	pid := 0
	if s.name != "" {
		pid = s.pid()
		if mode != "restart" && mode != "rollback" {
			probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			msg, e := exec.CommandContext(probeCtx, dst, "-update-protocol").Output()
			if e != nil || strings.TrimSpace(string(msg)) != "synaxis-update-1 "+clientProtocol {
				return errors.New("candidate does not support this service update protocol")
			}
		}
		if pid <= 0 {
			return errors.New("managed service is not running")
		}
	}
	raw := make([]byte, 16)
	rand.Read(raw)
	nonce := hex.EncodeToString(raw)
	request := filepath.Join(dir, "request")
	if pid != 0 {
		defer os.Remove(request)
		if err = os.Remove(request); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err = os.WriteFile(request, []byte(nonce), 0600); err != nil {
			return err
		}
		fmt.Println("Draining", s.name)
		if err = s.await(ctx, nonce, pid, old, true, wait); err != nil {
			if !bootstrap || !errors.Is(err, errNoDrain) {
				return err
			}
			fmt.Println("Legacy bootstrap: relying on operator-confirmed idle state")
		}
		if s.pid() != pid {
			return errors.New("service changed while draining")
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := guard(); err != nil {
		return err
	}
	activate := func() error {
		if pid == 0 {
			fmt.Println("Binary updated. Restart foreground clients manually.")
			return nil
		}
		if err := s.restart(); err != nil {
			return fmt.Errorf("service restart: %w", err)
		}
		if mode == "rollback" {
			check, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if data, e := exec.CommandContext(check, s.exe, "-update-protocol").Output(); e != nil || strings.TrimSpace(string(data)) != "synaxis-update-1 "+clientProtocol {
				time.Sleep(3 * time.Second)
				if newPID := s.pid(); newPID > 0 && newPID != pid {
					fmt.Println("Legacy service started. Verify its connection in Clients.")
					return nil
				}
				return errors.New("legacy service failed to start")
			}
		}
		return s.await(context.Background(), nonce, pid, next, false, false)
	}
	if mode == "restart" {
		return activate()
	}
	err = replaceClient(s.exe, dst, activate)
	if err != nil && errors.Is(err, errRestored) {
		result = "rolled back"
		if pid != 0 {
			if restartErr := s.restart(); restartErr != nil {
				return fmt.Errorf("%w; restart previous service: %v", err, restartErr)
			}
		}
	}
	if err == nil {
		fmt.Println("Installed", next)
	}
	return err
}

var errRestored = errors.New("previous binary restored")
var errNoDrain = errors.New("service did not acknowledge drain; older clients require --bootstrap after manually draining")

func replaceClient(target, dst string, activate func() error) error {
	backup := target + ".previous"
	tmp := filepath.Join(filepath.Dir(dst), "backup")
	if err := os.Link(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, backup); err != nil {
		return err
	}
	if err := os.Rename(dst, target); err != nil {
		return err
	}
	if err := activate(); err != nil {
		if restore := os.Rename(backup, target); restore != nil {
			return fmt.Errorf("activation failed: %v; restore failed: %w", err, restore)
		}
		return fmt.Errorf("%w: %v", errRestored, err)
	}
	return nil
}

var errCurrent = errors.New("already current")

// A source build may embed the same commit ID as an official archive.
// Only explicitly packaged releases can opt into unattended replacement.
func stableClient(ctx context.Context, path string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-update-channel")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	data, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(data)) == "stable"
}
