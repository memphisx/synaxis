//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// File inspection needs separate local consent. Directory discovery alone
// must never imply permission to transfer the contents of those directories.
func (a *agent) canInspectFiles() bool {
	return a.launchRoot != nil && os.Getenv("SYNAXIS_CHAT_FILES") == "1"
}

func (a *agent) inspectSession(c Command) {
	if !a.canInspectFiles() || !valid.MatchString(c.RequestID) || !valid.MatchString(c.ID) {
		return
	}
	page := &chatPage{ID: c.ID, Request: c.RequestID, Missing: true, Last: true}
	for _, p := range a.jobs {
		if p.ID != c.ID || p.OneShot == nil || p.WorkDir == "" || a.listing {
			continue
		}
		if c.Operation == "restore" || c.Operation == "restore-hunk" {
			if !slices.ContainsFunc(a.jobs, func(j *proc) bool { return j.Status == "running" && j.WorkDir == p.WorkDir }) {
				page.Missing = !a.restoreFile(p.WorkDir, c)
			}
			a.chatResponse = appendPage(a.chatResponse, page)
			return
		}
		a.listing = true
		path := p.WorkDir
		go func() {
			data, ok := a.sessionFile(path, c)
			if ok && len(data) <= chatBlock {
				page.Data = data
				page.Missing = false
			}
			a.Lock()
			if !page.Missing && (c.Operation == "read" || c.Operation == "snapshot-file") && a.canRestoreFiles() {
				page.Version = a.rememberVersion(path, c.Input, data)
			}
			a.listing = false
			a.chatResponse = appendPage(a.chatResponse, page)
			a.Unlock()
			a.notify()
		}()
		return
	}
	a.chatResponse = appendPage(a.chatResponse, page)
}

func visibleFile(path string) bool {
	if !validBrowsePath(path) || strings.ContainsAny(path, "\\\t") {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".key", ".pem", ".p12", ".pfx", ".jks", ".keystore":
		return false
	}
	return true
}

func (a *agent) sessionFile(base string, c Command) ([]byte, bool) {
	if !a.canInspectFiles() || base == "" || !workspaceAllowed(a.workspaceRoot, base) || !visibleFile(c.Input) {
		return nil, false
	}
	root, err := openLaunchDir(a.launchRoot, a.workspaceRoot, base)
	if err != nil {
		return nil, false
	}
	defer root.Close()
	if c.Operation == "preview" && c.Input == "" {
		return sessionPreview()
	}
	if c.Operation == "diff" || slices.Contains([]string{"snapshot", "snapshot-file", "snapshot-status", "search"}, c.Operation) {
		if a.gitMode == "" || c.Input != "" && c.Operation != "snapshot-file" {
			return nil, false
		}
		// Permit linked worktrees only when their Git metadata is also inside the configured root.
		fd, err := unix.Openat(int(root.Fd()), ".git", unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			fd, err = unix.Openat(int(root.Fd()), ".git", unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
			if err != nil {
				return nil, false
			}
			marker := os.NewFile(uintptr(fd), ".git")
			defer marker.Close()
			info, err := marker.Stat()
			if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
				return nil, false
			}
			data, err := io.ReadAll(io.LimitReader(marker, 8193))
			loc, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
			if err != nil || !ok || !filepath.IsAbs(loc) || !insideRoot(a.workspaceRoot, loc) {
				return nil, false
			}
		} else {
			unix.Close(fd)
		}
		if c.Operation == "search" {
			return a.searchProject(base, root, c.BranchRef)
		}
		if c.Operation != "diff" {
			return a.projectReview(base, root, c)
		}
		ref := "HEAD"
		if c.BranchRef != "" {
			if len(c.BranchRef) > 255 || !validBrowsePath(c.BranchRef) || strings.ContainsAny(c.BranchRef, " :~^?*[\\@{}") || strings.Contains(c.BranchRef, "..") {
				return nil, false
			}
			ref = "refs/heads/" + c.BranchRef
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		text, partial, err := gitCommand(ctx, root, chatBlock, "diff", "--no-ext-diff", "--no-textconv", "--relative", "--no-color", ref, "--", ".", ":(exclude,glob)**/.*", ":(exclude,glob)**/.*/**", ":(exclude,glob,icase)**/*.pem", ":(exclude,glob,icase)**/*.key", ":(exclude,glob,icase)**/*.pfx", ":(exclude,glob,icase)**/*.p12", ":(exclude,glob,icase)**/*.jks", ":(exclude,glob,icase)**/*.keystore")
		return []byte(text), err == nil && !partial
	}
	path := c.Input
	if c.Operation == "read" || c.Operation == "media" {
		if path == "" {
			return nil, false
		}
		path = filepath.Dir(path)
	}
	dir, err := openLaunchDir(root, base, filepath.Join(base, path))
	if err != nil {
		return nil, false
	}
	defer dir.Close()
	switch c.Operation {
	case "list":
		entries, err := dir.ReadDir(2049)
		if err != nil && err != io.EOF {
			return nil, false
		}
		var names []string
		for _, e := range entries {
			if len(names) == 256 {
				break
			}
			if !visibleFile(e.Name()) {
				continue
			}
			if e.IsDir() {
				names = append(names, e.Name()+"/")
			} else if e.Type().IsRegular() {
				names = append(names, e.Name())
			}
		}
		slices.Sort(names)
		data, err := json.Marshal(struct {
			Names   []string
			Partial bool
		}{names, len(entries) > 2048 || len(names) == 256})
		return data, err == nil
	case "read", "media":
		fd, err := unix.Openat(int(dir.Fd()), filepath.Base(c.Input), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			return nil, false
		}
		f := os.NewFile(uintptr(fd), "preview")
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > chatBlock {
			return nil, false
		}
		data, err := io.ReadAll(io.LimitReader(f, chatBlock+1))
		if c.Operation == "media" {
			kind := http.DetectContentType(data)
			return data, err == nil && len(data) <= chatBlock && slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "application/pdf"}, kind)
		}
		return data, err == nil && len(data) <= chatBlock && utf8.Valid(data) && !slices.Contains(data, byte(0))
	}
	return nil, false
}
