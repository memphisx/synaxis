//go:build !controlplane

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The dashboard can select only locally approved repositories. URLs never
// enter the reports, session history or the command protocol.
func trustedRemotes(raw, mode string) (map[string]string, error) {
	if raw == "" {
		return nil, nil
	}
	var remotes map[string]string
	bad := errors.New("SYNAXIS_GIT_REMOTES requires worktree mode and a single-line JSON object mapping up to 32 folder names to trusted public HTTPS repositories")
	if mode != "worktree" || len(raw) > 16384 || strings.ContainsAny(raw, "\r\n") || json.Unmarshal([]byte(raw), &remotes) != nil || len(remotes) == 0 || len(remotes) > 32 {
		return nil, bad
	}
	for alias, address := range remotes {
		u, err := url.Parse(address)
		if !treeName.MatchString(alias) || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path == "" || strings.ContainsAny(address, "?#\\ \r\n\t") || strings.ContainsAny(u.Path, "\x00\r\n") {
			return nil, bad
		}
	}
	return remotes, nil
}

func (a *agent) cloneRemote(c Command, r *gitResult) *gitResult {
	address, ok := a.gitRemotes[c.NewName]
	target := filepath.Join(a.workspaceRoot, c.NewName)
	r.Error = "Choose an available repository and a new workspace."
	if !ok || !workspaceAllowed(a.workspaceRoot, target) || !sameDirectory(a.launchRoot, a.workspaceRoot) {
		return r
	}
	if err := os.Mkdir(target, 0700); err != nil {
		r.Error = "This workspace already exists or cannot be created. Browse the workspace root."
		return r
	}
	r.Error = "Clone incomplete. Check repository access and inspect the new directory before retrying."
	dst, err := openLaunchDir(a.launchRoot, a.workspaceRoot, target)
	if err != nil {
		return r
	}
	defer dst.Close()
	if !sameDirectory(dst, target) {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, _, err = runGit(ctx, dst, 1024, "https", "-c", "http.followRedirects=false", "-c", "fetch.fsckObjects=true", "clone", "--single-branch", "--no-tags", "--no-recurse-submodules", "--", address, "."); err != nil {
		return r
	}
	head, _, err := gitCommand(ctx, dst, 128, "rev-parse", "--verify", "HEAD")
	if err != nil || !commitID.MatchString(head) || !sameDirectory(dst, target) {
		return r
	}
	r.Head = head
	r.Created = target
	r.Repository = target
	r.Error = ""
	return r
}
