//go:build !controlplane

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Only the worker's local configuration can authorize an import source.
func stageSources(raw, mode string) (map[string]string, error) {
	if raw == "" {
		return nil, nil
	}
	var paths map[string]string
	invalid := errors.New("SYNAXIS_GIT_SOURCES requires worktree mode and a single-line JSON object mapping absolute checkout paths to trusted absolute local Git paths")
	if mode != "worktree" || strings.ContainsAny(raw, "\n\r") || json.Unmarshal([]byte(raw), &paths) != nil || paths == nil {
		return nil, invalid
	}
	for dest, src := range paths {
		for _, p := range []string{dest, src} {
			if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" || strings.ContainsAny(p, "\x00\r\n") {
				return nil, invalid
			}
		}
	}
	return paths, nil
}

func workspaceGitMode() (string, error) {
	mode := os.Getenv("SYNAXIS_WORKSPACE_GIT")
	if mode == "" || ((mode == "read" || mode == "worktree") && os.Getenv("SYNAXIS_WORKSPACE_STRICT") == "1") {
		return mode, nil
	}
	return "", errors.New("workspace Git requires SYNAXIS_WORKSPACE_STRICT=1 and SYNAXIS_WORKSPACE_GIT=read or worktree")
}

func (a *agent) inspectGit(c Command) {
	if a.gitBusy || a.launchRoot == nil || !c.validGit(a.gitMode, a.workspaceRoot) {
		return
	}
	a.gitBusy = true
	go func() {
		result := a.workspaceGit(c)
		a.Lock()
		a.gitResult = result
		a.gitBusy = false
		a.Unlock()
		a.notify()
		// Reports are shared with connected operators. Drop the preview after
		// a minute instead of retransmitting its contents indefinitely.
		time.AfterFunc(time.Minute, func() {
			a.Lock()
			if a.gitResult == result {
				a.gitResult = nil
			}
			a.Unlock()
			a.notify()
		})
	}()
}

type previewBuffer struct {
	buf     bytes.Buffer
	max     int
	partial bool
}

func (b *previewBuffer) Write(p []byte) (int, error) {
	n := min(len(p), b.max-b.buf.Len())
	b.partial = b.partial || n < len(p)
	_, err := b.buf.Write(p[:n])
	return len(p), err
}

// Git metadata and checkout filters belong to the local repository.
// Enable only for trusted repositories. Never inherit client credentials.
func gitCommand(ctx context.Context, dir *os.File, limit int, args ...string) (string, bool, error) {
	return runGit(ctx, dir, limit, "", args...)
}

func runGit(ctx context.Context, dir *os.File, limit int, protocol string, args ...string) (string, bool, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "--no-optional-locks", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "color.ui=false", "-c", "log.showSignature=false"}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LANG=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=" + protocol, "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1"}
	cmd.WaitDelay = time.Second
	if err := pinLaunch(cmd, dir); err != nil {
		return "", false, err
	}
	out := &previewBuffer{max: limit}
	cmd.Stdout = out
	err := cmd.Run()
	return strings.TrimSuffix(strings.ToValidUTF8(out.buf.String(), "�"), "\n"), out.partial, err
}

func (a *agent) workspaceGit(c Command) *gitResult {
	r := &gitResult{SessionID: c.Parent, Request: c.ID, Path: c.WorkDir, Error: "Choose a trusted Git repository inside the workspace root."}
	if a.launchRoot == nil || !c.validGit(a.gitMode, a.workspaceRoot) {
		return r
	}
	dir, err := openLaunchDir(a.launchRoot, a.workspaceRoot, c.WorkDir)
	if err != nil {
		return r
	}
	defer dir.Close()
	if !sameDirectory(dir, c.WorkDir) {
		return r
	}
	if c.Operation == "clone-remote" {
		return a.cloneRemote(c, r)
	}
	marker := filepath.Join(c.WorkDir, ".git")
	info, err := os.Lstat(marker)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return r
	}
	if info.Mode().IsRegular() {
		// A linked worktree can point outside the configured root.
		if info.Size() > 8192 {
			return r
		}
		raw, err := os.ReadFile(marker)
		if err != nil {
			return r
		}
		gitdir, ok := strings.CutPrefix(strings.TrimSuffix(string(raw), "\n"), "gitdir: ")
		if !ok || !filepath.IsAbs(gitdir) || !insideRoot(a.workspaceRoot, gitdir) {
			return r
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	run := func(limit int, args ...string) string {
		if err != nil {
			return ""
		}
		var text string
		var partial bool
		text, partial, err = gitCommand(ctx, dir, limit, args...)
		r.Partial = r.Partial || partial
		return text
	}
	top := run(4096, "rev-parse", "--show-toplevel")
	common := run(4096, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || top != c.WorkDir || !insideRoot(a.workspaceRoot, common) {
		return r
	}
	r.Error = "Unable to read Git state. Check the repository and try again."
	r.Head = run(128, "rev-parse", "--verify", "HEAD")
	if err != nil || !commitID.MatchString(r.Head) {
		r.Error = "A committed HEAD is required for this workspace."
		return r
	}
	if filepath.Base(common) == ".git" && workspaceAllowed(a.workspaceRoot, filepath.Dir(common)) {
		r.Repository = filepath.Dir(common)
	}
	r.CanCreate = a.gitMode == "worktree" && info.IsDir() && c.WorkDir != a.workspaceRoot
	r.CanClone = r.CanCreate
	r.CanImport = r.CanCreate && a.gitSources[c.WorkDir] != ""
	if c.Operation == "branch-worktree" || c.Operation == "worktree" || c.Operation == "stage-worktree" || c.Operation == "clone-local" {
		r.Error = "Repository changed or cannot create a sibling checkout. Inspect Git again."
		if !r.CanCreate || c.RequestID != r.Head {
			return r
		}
		base := r.Head
		if c.Operation == "branch-worktree" {
			r.Error = "The selected branch changed or disappeared. Inspect Git again."
			tip := run(512, "show-ref", "--verify", "--hash", "refs/heads/"+c.BranchRef)
			if err != nil || tip != c.BaseCommit {
				return r
			}
			base = tip
		}
		if c.Operation == "stage-worktree" {
			r.Error = "The published commit is unavailable in this repository. Make it available locally before retrying."
			if !commitID.MatchString(c.BaseCommit) {
				return r
			}
			kind, _, lookup := gitCommand(ctx, dir, 32, "cat-file", "-t", c.BaseCommit)
			if lookup != nil && r.CanImport {
				r.Error = "Could not import the published commit. Check the configured local repository and revision."
				source := a.gitSources[c.WorkDir]
				if real, e := filepath.EvalSymlinks(source); e != nil || real != source {
					return r
				}
				if _, _, e := runGit(ctx, dir, 1024, "file", "-c", "fetch.fsckObjects=true", "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "--", source, c.BaseCommit); e != nil {
					return r
				}
				kind, _, lookup = gitCommand(ctx, dir, 32, "cat-file", "-t", c.BaseCommit)
			}
			if kind != "commit" || lookup != nil {
				return r
			}
			base = c.BaseCommit
		}
		target := c.WorkDir + "-" + c.NewName
		if !workspaceAllowed(a.workspaceRoot, target) || len(filepath.Base(target)) > 255 {
			return r
		}
		r.Error = "Destination already exists or cannot be accessed."
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			return r
		}
		if c.Operation == "clone-local" {
			// Reserve the directory before invoking Git. Never reuse an existing target.
			if err := os.Mkdir(target, 0700); err != nil {
				return r
			}
			r.Error = "Clone incomplete. Inspect the new directory before retrying."
			dst, e := openLaunchDir(a.launchRoot, a.workspaceRoot, target)
			if e != nil {
				return r
			}
			defer dst.Close()
			if !sameDirectory(dst, target) || !sameDirectory(dir, c.WorkDir) {
				return r
			}
			if _, _, e = runGit(ctx, dst, 1024, "file", "clone", "--no-local", "--no-checkout", "--no-tags", "--", c.WorkDir, "."); e != nil {
				return r
			}
			if _, _, e = gitCommand(ctx, dst, 1024, "checkout", "-b", "synaxis/"+c.NewName, base, "--"); e != nil {
				return r
			}
			if _, _, e = gitCommand(ctx, dst, 1024, "remote", "remove", "origin"); e != nil {
				return r
			}
			r.Created = target
			r.Repository = target
			r.Error = ""
			return r
		}
		r.Error = "Worktree creation failed. Check the branch name and local repository before retrying."
		run(1024, "worktree", "add", "-b", "synaxis/"+c.NewName, "--", target, base)
		if err != nil {
			return r
		}
		r.Head = base
		r.Created = target
		r.Error = ""
		return r
	}
	r.Branch = run(1024, "branch", "--show-current")
	r.Status = run(8192, "status", "--short", "--untracked-files=normal", "--ignore-submodules=all")
	refs := run(12288, "for-each-ref", "--sort=-committerdate", "--format=%(objectname) %(refname:strip=2)", "refs/heads/")
	var names []string
	for line := range strings.SplitSeq(refs, "\n") {
		head, branch, ok := strings.Cut(line, " ")
		if !ok || !commitID.MatchString(head) || branch == "" {
			continue
		}
		names = append(names, branch)
		if r.CanCreate && len(branch) <= 255 && branch != r.Branch {
			r.BranchTips = append(r.BranchTips, gitCheckout{Branch: branch, Head: head})
		}
	}
	r.Branches = strings.Join(names, "\n")
	r.History = run(4096, "log", "-8", "--format=%h %s", "HEAD")
	r.Conflicts = run(4096, "diff", "--name-only", "--diff-filter=U", "--no-ext-diff", "--no-textconv", "--")
	raw := run(32768, "worktree", "list", "--porcelain", "-z")
	r.Checkouts = a.otherCheckouts(raw, c.WorkDir)
	if c.Operation == "stage-diff" {
		r.Error = "Could not compare the starting commit. Refresh Git and check the repository."
		if !commitID.MatchString(c.BaseCommit) || r.Head != c.RequestID {
			return r
		}
		r.Diff = run(32768, "diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", "--no-color", c.BaseCommit, r.Head, "--")
	}
	if c.Operation == "diff" {
		r.Diff = run(32768, "diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", "--no-color", r.Head, "--")
	}
	if err == nil {
		r.Error = ""
	}
	return r
}

func sameDirectory(f *os.File, path string) bool {
	a, err := f.Stat()
	if err != nil {
		return false
	}
	b, err := os.Stat(path)
	return err == nil && os.SameFile(a, b)
}
func insideRoot(root, path string) bool {
	actual, err := filepath.EvalSymlinks(path)
	if err != nil || actual != path {
		return false
	}
	rel, err := filepath.Rel(root, actual)
	return err == nil && filepath.IsLocal(rel)
}

// Porcelain -z separates fields with NUL and worktrees with an extra
// NUL. Ignore a truncated last record and paths outside the client root.
func (a *agent) otherCheckouts(raw, selected string) []gitCheckout {
	var rows []gitCheckout
	for len(rows) < 32 {
		block, rest, ok := strings.Cut(raw, "\x00\x00")
		if !ok {
			break
		}
		raw = rest
		var item gitCheckout
		stale := false
		for _, field := range strings.Split(block, "\x00") {
			key, value, _ := strings.Cut(field, " ")
			switch key {
			case "worktree":
				item.Path = value
			case "branch":
				item.Branch = strings.TrimPrefix(value, "refs/heads/")
			case "HEAD":
				item.Head = value
			case "bare", "prunable":
				stale = true
			}
		}
		if stale || item.Path == "" || item.Path == selected || !commitID.MatchString(item.Head) {
			continue
		}
		dir, err := openLaunchDir(a.launchRoot, a.workspaceRoot, item.Path)
		if err != nil {
			continue
		}
		valid := sameDirectory(dir, item.Path)
		dir.Close()
		if valid {
			rows = append(rows, item)
		}
	}
	return rows
}

// Recheck the pinned directory immediately before starting a review. The
// operator may have spent time adjusting launch settings since creation.
func matchesStageCommit(dir *os.File, head string) bool {
	if !commitID.MatchString(head) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	top, partial, err := gitCommand(ctx, dir, 4096, "rev-parse", "--show-toplevel")
	if err != nil || partial || !sameDirectory(dir, top) {
		return false
	}
	current, _, err := gitCommand(ctx, dir, 128, "rev-parse", "--verify", "HEAD")
	if err != nil || current != head {
		return false
	}
	changes, partial, err := gitCommand(ctx, dir, 1, "status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=all")
	return err == nil && !partial && changes == ""
}
