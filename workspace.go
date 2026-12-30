//go:build !controlplane

package main

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// Directory discovery is opt-in. Walk one component at a time through an
// os.Root so a concurrent symlink replacement cannot escape the configured tree.
func workspaceListing(root, relative, request string) *workspacePage {
	page := &workspacePage{Request: request, Error: "Directory unavailable"}
	if root == "" || !filepath.IsAbs(root) || !validWorkspace(root) || !validBrowsePath(relative) {
		return page
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return page
	}
	defer tree.Close()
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
		page := workspaceListing(a.workspaceRoot, c.WorkDir, c.ID)
		a.Lock()
		a.workspace = page
		a.listing = false
		a.Unlock()
		a.notify()
	}()
}
