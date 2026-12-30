//go:build !controlplane

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Directory discovery is opt-in. Walk one component at a time through an
// os.Root so a concurrent symlink replacement cannot escape the configured tree.
func workspaceListing(root, relative, request string) *workspacePage {
	return listWorkspace(root, relative, request, nil)
}

func listWorkspace(root, relative, request string, pinned *os.File) *workspacePage {
	page := &workspacePage{Request: request, Error: "Directory unavailable"}
	if root == "" || !filepath.IsAbs(root) || !validWorkspace(root) || !validBrowsePath(relative) {
		return page
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return page
	}
	defer tree.Close()
	if pinned != nil {
		expected, err := pinned.Stat()
		current, statErr := tree.Stat(".")
		if err != nil || statErr != nil || !os.SameFile(expected, current) {
			return page
		}
	}
	rel := "."
	if relative != "" {
		for _, part := range strings.Split(relative, "/") {
			rel = filepath.Join(rel, part)
			info, err := tree.Lstat(rel)
			if err != nil || !info.IsDir() {
				return page
			}
		}
	}
	dir, err := tree.Open(rel)
	if err != nil {
		return page
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !info.IsDir() {
		return page
	}
	entries, err := dir.ReadDir(1025)
	if err != nil && len(entries) == 0 && err != io.EOF {
		return page
	}
	marker, statErr := tree.Lstat(filepath.Join(rel, ".git"))
	page.Repository = statErr == nil && (marker.IsDir() || marker.Mode().IsRegular())
	page.Path = filepath.Join(root, relative)
	page.Relative = relative
	page.Error = ""
	page.Partial = len(entries) > 1024
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !validBrowsePath(name) || !validWorkspace(filepath.Join(page.Path, name)) {
			continue
		}
		if len(page.Dirs) == 128 {
			page.Partial = true
			break
		}
		git, err := tree.Lstat(filepath.Join(rel, name, ".git"))
		page.Dirs = append(page.Dirs, workspaceEntry{Name: name, Git: err == nil && (git.IsDir() || git.Mode().IsRegular())})
	}
	sort.Slice(page.Dirs, func(i, j int) bool { return page.Dirs[i].Name < page.Dirs[j].Name })
	return page
}

func validBrowsePath(path string) bool {
	if path == "" {
		return true
	}
	if !utf8.ValidString(path) || len(path) > 4096 || strings.ContainsAny(path, "\x00\r\n") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || strings.HasPrefix(part, ".") || len(part) > 255 {
			return false
		}
	}
	return true
}

func (a *agent) browse(c Command) {
	if a.workspaceRoot == "" || a.listing || !valid.MatchString(c.ID) {
		return
	}
	a.listing = true
	go func() {
		page := listWorkspace(a.workspaceRoot, c.WorkDir, c.ID, a.launchRoot)
		a.Lock()
		a.workspace = page
		a.listing = false
		a.Unlock()
		a.notify()
	}()
}

// Strict mode holds the configured root open for the lifetime of the worker.
// Pin each component before looking up the next one, including the last
// directory. An exchanged path cannot redirect a subsequent child chdir.
func openLaunchDir(root *os.File, base, path string) (*os.File, error) {
	if !workspaceAllowed(base, path) || base == "" {
		return nil, os.ErrInvalid
	}
	relative := "."
	if path != "" {
		var err error
		relative, err = filepath.Rel(base, path)
		if err != nil {
			return nil, err
		}
	}
	current := root
	for _, part := range strings.Split(relative, "/") {
		fd, err := unix.Openat(int(current.Fd()), part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if current != root {
			current.Close()
		}
		if err != nil {
			return nil, err
		}
		current = os.NewFile(uintptr(fd), part)
	}
	return current, nil
}

// exec.Cmd accepts a path but not a directory descriptor. Start the same
// client in a child, then fchdir and replace it with the original command.
// Keep the PTY, process group, resource controls and argument boundaries.
func pinLaunch(cmd *exec.Cmd, dir *os.File) error {
	if cmd.Err != nil {
		return cmd.Err
	}
	if !filepath.IsAbs(cmd.Path) || len(cmd.ExtraFiles) != 0 {
		return os.ErrInvalid
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd.Args = append([]string{self, "-workspace-exec", cmd.Path}, cmd.Args...)
	cmd.Path = self
	cmd.Dir = ""
	cmd.ExtraFiles = []*os.File{dir}
	return nil
}

func workspaceExec(args []string) error {
	if len(args) < 2 || !filepath.IsAbs(args[0]) {
		return os.ErrInvalid
	}
	if err := unix.Fchdir(3); err != nil {
		return err
	}
	if err := unix.Close(3); err != nil {
		return err
	}
	os.Unsetenv("PWD")
	return unix.Exec(args[0], args[1:], os.Environ())
}

func checkWorkspaceMode(base string) error {
	switch os.Getenv("SYNAXIS_WORKSPACE_STRICT") {
	case "", "0":
		return nil
	case "1":
		if filepath.IsAbs(base) && base != "/" && validWorkspace(base) {
			return nil
		}
	}
	return errors.New("use SYNAXIS_WORKSPACE_STRICT=0 or 1 and configure a non-root SYNAXIS_WORKSPACE_ROOT for strict mode")
}
