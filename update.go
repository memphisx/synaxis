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
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const updateUsage = "synaxis update [check|rollback|history] [--version vX.Y.Z | --local FILE | --build] [--when-idle] [--bootstrap] [--switch-to-release]"

type updateEvent struct {
	At               time.Time
	From, To, Result string
}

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
		r, err := lookupRelease(ctx, *tag)
		if err != nil {
			return err
		}
		fmt.Printf("Installed %s (%s)\nPublished %s\n", old, s.exe, r.Tag)
		return nil
	}
	if mode != "install" && mode != "rollback" && mode != "restart" {
		return errors.New(updateUsage)
	}
	if mode != "install" && (*build || *local != "" || *tag != "" || *release) {
		return errors.New(updateUsage)
	}
	if mode == "install" && !*build && *local == "" && !revisionPattern.MatchString(old) && !*release {
		return errors.New("development client protected; use --build, --local or explicitly --switch-to-release")
	}
	return s.performUpdate(ctx, mode, old, *wait, *bootstrap, func(dst string) error {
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
			fmt.Println("Verifying", r.Tag, r.archive())
			return r.download(ctx, dst)
		}
	})
}
func (s clientService) performUpdate(ctx context.Context, mode, old string, wait, bootstrap bool, stage func(string) error) (err error) {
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
		if err = stage(dst); err != nil {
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
	activate := func() error {
		if pid == 0 {
			fmt.Println("Binary updated. Restart foreground clients manually.")
			return nil
		}
		if err := s.restart(); err != nil {
			return fmt.Errorf("service restart: %w", err)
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
