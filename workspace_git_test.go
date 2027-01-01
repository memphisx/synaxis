//go:build !controlplane

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Go test binary replaces main. Exercise the same directory-descriptor
// handoff that a packaged worker uses when launching Git.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "-api-turn" {
		apiMain()
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == "-workspace-exec" {
		if err := workspaceExec(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

func TestWorkspaceGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "repo space")
	if err = os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = folder
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1"}
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, string(b), err)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("test.txt", "initial\n")
	git("add", "test.txt")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "Initial")
	reviewer := filepath.Join(root, "remote review")
	git("clone", "--no-hardlinks", folder, reviewer)
	write("test.txt", "changed\n")
	write("private.txt", "DO NOT INCLUDE")
	f, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a := agent{workspaceRoot: root, launchRoot: f, gitMode: "read"}
	c := Command{ID: "a", WorkDir: folder, Operation: "status"}
	status := a.workspaceGit(c)
	if status.Error != "" || status.Branch != "main" || status.Branches != "main" || !strings.Contains(status.History, "Initial") || !strings.Contains(status.Status, "?? private.txt") || status.Diff != "" || status.CanCreate {
		t.Fatalf("%+v", status)
	}
	c.Operation = "diff"
	diff := a.workspaceGit(c)
	if !strings.Contains(diff.Diff, "+changed") || strings.Contains(diff.Diff, "DO NOT INCLUDE") {
		t.Fatal(diff)
	}
	c.Operation = "worktree"
	c.RequestID = status.Head
	c.NewName = "review"
	reject := func() {
		if a.workspaceGit(c).Error == "" {
			t.Fatal("accepted invalid worktree request", c)
		}
	}
	reject()
	c.Operation = "clone-local"
	reject()
	a.gitMode = "worktree"
	c.NewName = "independent"
	clone := a.workspaceGit(c)
	if clone.Error != "" || clone.Created != folder+"-independent" {
		t.Fatal(clone)
	}
	reject()
	cloned := a.workspaceGit(Command{ID: "c", Operation: "status", WorkDir: clone.Created})
	if cloned.Error != "" || cloned.Head != status.Head || cloned.Branch != "synaxis/independent" || cloned.Status != "" || cloned.Repository != clone.Created {
		t.Fatal(cloned)
	}
	if _, err := os.Stat(filepath.Join(clone.Created, "private.txt")); !os.IsNotExist(err) {
		t.Fatal("untracked file copied")
	}
	if remotes, err := exec.Command("git", "-C", clone.Created, "remote").Output(); err != nil || len(remotes) != 0 {
		t.Fatal("clone still has a remote")
	}
	c.Operation = "worktree"
	c.NewName = "../bad"
	reject()
	c.NewName = "review"
	c.RequestID = strings.Repeat("0", 40)
	reject()
	c.RequestID = status.Head
	created := a.workspaceGit(c)
	if created.Error != "" || created.Created != folder+"-review" {
		t.Fatal(created)
	}
	reject()
	content, err := os.ReadFile(filepath.Join(created.Created, "test.txt"))
	if err != nil || string(content) != "initial\n" {
		t.Fatal(err, string(content))
	}
	if git("branch", "--show-current") != "main" || !strings.Contains(git("diff"), "+changed") {
		t.Fatal("changed original checkout")
	}
	c.Operation = "status"
	c.WorkDir = created.Created
	if w := a.workspaceGit(c); w.Error != "" || w.Branch != "synaxis/review" || w.CanCreate || w.Status != "" || len(w.Checkouts) != 1 || w.Checkouts[0].Path != folder || w.Checkouts[0].Branch != "main" {
		t.Fatal(w)
	}
	c.WorkDir = folder
	c.Operation = "diff"
	write("test.txt", strings.Repeat("very long diff\n", 5000))
	if d := a.workspaceGit(c); !d.Partial || len(d.Diff) > 32768 {
		t.Fatal("missing diff cap", len(d.Diff))
	}
	// Make a real merge conflict between the two disposable branches.
	write("test.txt", "one\n")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-am", "one")
	folder = created.Created
	write("test.txt", "two\n")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-am", "two")
	published := git("rev-parse", "HEAD")
	comparison := Command{ID: "compare", WorkDir: folder, Parent: "completed", Operation: "stage-diff", RequestID: published, BaseCommit: status.Head}
	if result := a.workspaceGit(comparison); result.Error != "" || !strings.Contains(result.Diff, "+two") {
		t.Fatal("committed diff unavailable", result)
	}
	comparison.RequestID = status.Head
	if result := a.workspaceGit(comparison); result.Error == "" || result.Diff != "" {
		t.Fatal("stale comparison succeeded")
	}

	folder = c.WorkDir
	fork := Command{ID: "fork", WorkDir: folder, Operation: "branch-worktree", NewName: "parallel", RequestID: git("rev-parse", "HEAD"), BranchRef: "synaxis/review", BaseCommit: status.Head}
	if a.workspaceGit(fork).Error == "" {
		t.Fatal("accepted stale branch")
	}
	fork.BaseCommit = published
	if got := a.workspaceGit(fork); got.Error != "" || git("-C", got.Created, "rev-parse", "HEAD") != published {
		t.Fatal(got)
	}
	next := Command{ID: "next", WorkDir: folder, Operation: "stage-worktree", RequestID: git("rev-parse", "HEAD"), NewName: "stage2", BaseCommit: strings.Repeat("0", 40)}
	if result := a.workspaceGit(next); result.Error == "" || result.Created != "" {
		t.Fatal("missing commit used HEAD")
	}
	next.BaseCommit = published
	remote := next
	remote.WorkDir = reviewer
	remote.RequestID = status.Head
	if result := a.workspaceGit(remote); result.Error == "" || result.CanImport {
		t.Fatal("unexpected import without a local source")
	}
	a.gitSources = map[string]string{reviewer: folder}
	if result := a.workspaceGit(remote); result.Error != "" || !result.CanImport || result.Head != published {
		t.Fatalf("local import: %+v", result)
	}
	if git("-C", reviewer, "rev-parse", "HEAD") != status.Head || git("-C", reviewer, "rev-parse", "synaxis/stage2") != published {
		t.Fatal("wrong source revision or destination changed")
	}
	if _, err := os.Stat(filepath.Join(reviewer, ".git", "FETCH_HEAD")); !os.IsNotExist(err) {
		t.Fatal("unexpected FETCH_HEAD")
	}
	a.gitSources = nil
	checkout := a.workspaceGit(next)
	if checkout.Error != "" {
		t.Fatal(checkout.Error)
	}
	if data, err := os.ReadFile(filepath.Join(checkout.Created, "test.txt")); err != nil || string(data) != "two\n" {
		t.Fatalf("review checkout %q %v", data, err)
	}
	reviewDir, err := os.Open(checkout.Created)
	if err != nil {
		t.Fatal(err)
	}
	defer reviewDir.Close()
	if !matchesStageCommit(reviewDir, published) || matchesStageCommit(reviewDir, next.RequestID) {
		t.Fatal("revision guard did not check HEAD")
	}
	if err := os.WriteFile(filepath.Join(checkout.Created, "untracked"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if matchesStageCommit(reviewDir, published) {
		t.Fatal("accepted a modified review checkout")
	}
	merge := exec.Command("git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "merge", "--no-commit", "synaxis/review")
	merge.Dir = folder
	merge.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1"}
	if merge.Run() == nil {
		t.Fatal("expected conflict")
	}
	if d := a.workspaceGit(c); d.Conflicts != "test.txt" || d.Error != "" {
		t.Fatalf("%+v", d)
	}
	fake := "worktree " + t.TempDir() + "\x00HEAD " + status.Head + "\x00\x00worktree " + created.Created + "\x00HEAD " + status.Head
	if len(a.otherCheckouts(fake, folder)) > 0 {
		t.Fatal("exposed external or incomplete checkout")
	}
	c.WorkDir = filepath.Join(root, "outside")
	if err := os.Symlink(folder, c.WorkDir); err != nil {
		t.Fatal(err)
	}
	if a.workspaceGit(c).Error == "" {
		t.Fatal("followed directory symlink")
	}
}

func TestWorkspaceGitSettings(t *testing.T) {
	t.Setenv("SYNAXIS_WORKSPACE_GIT", "worktree")
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "0")
	if _, err := workspaceGitMode(); err == nil {
		t.Fatal("accepted unrestricted Git")
	}
	t.Setenv("SYNAXIS_WORKSPACE_STRICT", "1")
	for _, mode := range []string{"", "read", "worktree", "write"} {
		t.Setenv("SYNAXIS_WORKSPACE_GIT", mode)
		got, err := workspaceGitMode()
		if (err != nil) != (mode == "write") || (err == nil && got != mode) {
			t.Fatal(mode, got, err)
		}
	}
}

func TestStageSources(t *testing.T) {
	const valid = `{"/work/one":"/mounted/reference.git"}`
	for _, s := range []string{"null", "[]", `{"/work":"https://example.invalid"}`, `{"foo":"/tmp"}`, `{"/one":"/tmp/../other"}`, valid + "\n"} {
		if _, err := stageSources(s, "worktree"); err == nil {
			t.Fatal(s)
		}
	}
	if _, err := stageSources(valid, "read"); err == nil {
		t.Fatal("read mode allowed import")
	}
	paths, err := stageSources(valid, "worktree")
	if err != nil || paths["/work/one"] != "/mounted/reference.git" {
		t.Fatal(err, paths)
	}
}
