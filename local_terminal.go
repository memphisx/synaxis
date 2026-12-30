//go:build !controlplane

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"
)

// The broker accepts a constrained launch or a Synaxis interactive session ID.
// No raw Command, executable, environment or provider directory crosses the socket.
type localRequest struct {
	Tool, Profile, WorkDir, ID, Open, Conversation string
	Width                                          int
}

func socketPath(home, client, server string) string {
	return filepath.Join(home, ".synaxis", "terminals", pairDigest(client + "\x00" + strings.TrimRight(server, "/"))[:20]+".sock")
}
func privateSocketDir(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return errors.New("terminal directory must be private and owned by this user")
	}
	return nil
}
func (a *agent) broker(ctx context.Context, path string) (func(), error) {
	if err := privateSocketDir(path); err != nil {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if errors.Is(err, syscall.EADDRINUSE) {
		c, e := net.DialTimeout("unix", path, time.Second)
		if e == nil {
			c.Close()
		} else if errors.Is(e, syscall.ECONNREFUSED) {
			if st, e := os.Lstat(path); e == nil && st.Mode()&os.ModeSocket != 0 && os.Remove(path) == nil {
				l, err = net.Listen("unix", path)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				stop := context.AfterFunc(ctx, func() { conn.Close() })
				defer stop()
				a.localTerminal(ctx, conn)
			}()
		}
	}()
	return func() { cancel(); l.Close(); wg.Wait() }, nil
}

func (a *agent) localJob(r localRequest) (*proc, error) {
	a.Lock()
	defer a.Unlock()
	if r.ID == "" {
		if a.capacityError || a.capacity != nil && (a.capacity.HostUSD > 0 || a.capacity.ProfileUSD > 0) {
			return nil, errors.New("launch through the dashboard for server budget checks")
		}
		if providerTool(binaries[r.Tool]) == "" || r.WorkDir == "" || !validWorkspace(r.WorkDir) {
			return nil, errors.New("invalid local launch")
		}
		r.ID = rand.Text()
		a.applyLocked(Command{Action: "start", Tool: r.Tool, Profile: r.Profile, WorkDir: r.WorkDir, Open: r.Open, Conversation: r.Conversation, ID: r.ID})
		a.notify()
	}
	for _, p := range a.jobs {
		if p.ID != r.ID {
			continue
		}
		if p.Status == "failed" {
			return nil, fmt.Errorf("launch failed: %s", p.Output)
		}
		if p.Status != "running" || p.OneShot != nil || providerTool(binaries[p.Tool]) == "" {
			break
		}
		if r.Width >= 40 && r.Width <= 300 {
			p.adjust(adjustment{Field: "columns", Value: r.Width}, a.mode)
		}
		return p, nil
	}
	return nil, errors.New("session unavailable. Check client capacity, profile and interactive session ID")
}
func (a *agent) localTerminal(ctx context.Context, c net.Conn) {
	c.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReaderSize(c, 16384)
	line, err := reader.ReadSlice('\n')
	var r localRequest
	if err != nil || json.Unmarshal(line, &r) != nil {
		return
	}
	p, err := a.localJob(r)
	if err != nil {
		fmt.Fprintln(c, "ERROR", err)
		return
	}
	if _, err = fmt.Fprintln(c, "OK", p.ID); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				a.apply(Command{ID: p.ID, Action: "input", Input: string(buf[:n])})
			}
			if err != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	var pos int64
	for {
		a.Lock()
		if pos < p.Offset {
			pos = p.Offset
		}
		chunk := bytes.Clone(p.Output[pos-p.Offset:])
		pos += int64(len(chunk))
		running := p.Status == "running"
		a.Unlock()
		if len(chunk) > 0 {
			if _, err := c.Write(chunk); err != nil {
				return
			}
		}
		if !running {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

func localCommand(action string, args []string) error {
	f := flag.NewFlagSet(action, flag.ContinueOnError)
	name := f.String("client", os.Getenv("SYNAXIS_CLIENT"), "client running with -local")
	serverURL := os.Getenv("SYNAXIS_SERVER")
	if serverURL == "" {
		serverURL = "http://127.0.0.1:8080"
	}
	server := f.String("server", serverURL, "paired control plane URL")
	defaultProfile := os.Getenv("SYNAXIS_PROFILE")
	if defaultProfile == "" {
		defaultProfile = "default"
	}
	profile := f.String("profile", defaultProfile, "profile name")
	mode := f.String("open", "", "resume, agents or attach")
	conversation := f.String("conversation", "", "provider session ID")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 || !valid.MatchString(*name) {
		return errors.New("use run -client NAME -server URL [-profile PROFILE] codex|claude|hermes or attach -client NAME -server URL SESSION_ID")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := socketPath(home, *name, *server)
	if err = privateSocketDir(path); err != nil {
		return err
	}
	var r localRequest
	if action == "attach" {
		r.ID = f.Arg(0)
		if !valid.MatchString(r.ID) {
			return errors.New("invalid Synaxis session ID")
		}
	} else {
		r.Tool = providerTool(f.Arg(0))
		r.Profile = *profile
		r.Open = *mode
		r.Conversation = *conversation
		if r.Tool == "" || !valid.MatchString(r.Profile) {
			return errors.New("invalid provider or profile")
		}
		r.WorkDir, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("a local interactive terminal is required")
	}
	r.Width, _, _ = term.GetSize(fd)
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return errors.New("no local broker. Start the client with -local and match its -client and -server")
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if err = json.NewEncoder(c).Encode(r); err != nil {
		return err
	}
	reader := bufio.NewReader(c)
	response, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(response, "OK ") {
		return errors.New(strings.TrimSpace(response))
	}
	fmt.Fprintln(os.Stderr, "Synaxis session", strings.TrimSpace(response[3:]), "· Ctrl+] detaches. Dashboard operators can see and control this terminal.")
	c.SetDeadline(time.Time{})
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, state)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	go func() {
		defer c.Close()
		buf := make([]byte, 4096)
		for {
			n, e := os.Stdin.Read(buf)
			data, _, detach := bytes.Cut(buf[:n], []byte{29})
			if len(data) > 0 {
				if _, err := c.Write(data); err != nil {
					return
				}
			}
			if detach || e != nil {
				return
			}
		}
	}()
	_, err = io.Copy(os.Stdout, reader)
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}
