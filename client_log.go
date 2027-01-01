//go:build !controlplane

package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/unix"
)

// Keep a private, bounded copy of client diagnostics even under launchd.
// Session output, provider stderr, command inputs and credentials do not belong here.
type clientLog struct {
	mu   sync.Mutex
	path string
}

func (w *clientLog) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if info, err := os.Lstat(w.path); err == nil && info.Mode().IsRegular() && info.Size()+int64(len(data)) > 1<<20 {
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(w.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return 0, fmt.Errorf("expected private regular client log")
	}
	return f.Write(data)
}

func startClientLog(name string) {
	if !valid.MatchString(name) {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".synaxis")
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Print("Client log directory unavailable")
		return
	}
	w := &clientLog{path: filepath.Join(dir, "client-"+name+".log")}
	if _, err := w.Write(nil); err != nil {
		log.Printf("Cannot open client log: %v", err)
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, w))
	log.Printf("Starting client=%s revision=%s", name, buildRevision)
}
