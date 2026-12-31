[Manual](../README.md#everyday-use) / Everyday use

# Workspaces and Git

Choose working directories and prepare isolated checkouts for parallel work.

## Workspace discovery

In **New session**, **Load project role** fills in the harness, profile and workspace for a role assigned to this client. For structured runs it also prepares the model, project goal and shared instructions. Review the settings before launching. Clear an existing prompt before loading a different role. **Recent workspaces** lists up to eight distinct directories from retained sessions on the chosen machine, newest first. Bookmarked paths appear separately.

To enable **Browse workspaces**, start a client with `SYNAXIS_WORKSPACE_ROOT=/absolute/path/to/projects`. The operator can browse visible directories underneath this root and select a launch path. The client skips dot directories and symlinks, checks for a Git marker without reading repository contents and returns up to 128 entries per directory. A large directory can produce a partial listing. The most recent listing is shared with connected operators. Bookmarks are stored in the current browser per client, up to 20 paths.

By default the discovery root limits browsing only. Operators can still enter other absolute paths.

To restrict starting directories, set both variables on the client before starting it or installing its user service.

```sh
export SYNAXIS_WORKSPACE_ROOT="$HOME/projects"
export SYNAXIS_WORKSPACE_STRICT=1
```

The dashboard shows the resolved launch root. A blank working directory starts at that root. Sessions, follow-ups, delegated jobs, supervisor launches and optional shells must start there or in a visible subdirectory. The worker checks the directory on each launch and rejects hidden components, symlinks beneath the root, missing folders and traversal. If the root is moved or replaced, restart the client to select the new directory. Reinstall an existing service to change its configuration.

This setting governs the initial working directory only. A process can subsequently change directories, read files and run commands with the permissions of the client account. Use OS isolation for untrusted work and keep remote shells disabled unless needed.

## Inspect a repository and prepare parallel sessions

Git access is disabled by default. Enable it on a client with Git installed, strict workspace mode enabled and a root containing **trusted repositories only**. Set `SYNAXIS_WORKSPACE_GIT=read` for inspection or `SYNAXIS_WORKSPACE_GIT=worktree` to also allow creating branches and checkouts. Set the variable before starting the client or installing its service.

1. Under **New session → Browse workspaces**, open a repository and choose **Inspect Git**. Check the current branch, short status, local branches and last eight commits. Conflicted files appear in a separate warning. **Other worktrees** lets you select a different existing checkout inside the configured root.
2. **Show tracked diff** compares the working tree to the displayed commit, including staged and unstaged changes. The preview is limited to 32 KiB. Untracked files appear by name in status. Submodule changes are excluded.
### Choose a checkout

**Independent local clone** copies the committed repository history into a new sibling directory with independent Git objects, a new `synaxis/<name>` branch and no configured remotes. Uncommitted changes remain in the original checkout. A failed or timed-out clone may leave an incomplete directory. Inspect it locally before retrying.
For a shared Git history, choose **New worktree** on a main checkout below the workspace root. For example, naming the worktree `review` in `projects/app` creates the branch `synaxis/review` and sibling directory `projects/app-review`. Choose the inspected HEAD or a local branch under **Start from**. Synaxis shows the commit and refuses to proceed if the selected branch moves before creation. The original checkout keeps its changes.
Choose **Use new worktree**, review the launch settings and start a session. Repeat with a different name for another agent. Worktrees share Git history and refs. Commit or preserve changes before cleaning them up locally. Synaxis does not remove worktrees automatically.

In **Sessions → Session details → Review workspace changes**, inspect a running or retained session whose launch directory is the repository root. The diff reflects the current checkout, including edits made by other processes. It is a live review aid and does not preserve historical patches.

Connected operators can see requested Git previews, including filenames, commit subjects and any secrets in a displayed diff. The client clears the preview after one minute. Git runs with hooks disabled, but local repository configuration can still affect operations, including checkout filters. Use a dedicated OS account for isolation. If an operation times out, inspect local branches and worktrees before trying again.

For agent-to-agent review, see [commit handoff](../automation/workflows.md#hand-off-a-committed-stage-for-independent-review).

## Clone an approved HTTPS repository

On a client with strict workspace and worktree mode enabled, set the approved repositories before starting the client or installing its service.

```sh
export SYNAXIS_GIT_REMOTES='{"demo":"https://github.com/memphisx/synaxis.git"}'
```

In **New session → Browse workspaces**, open **Clone a repository** at the workspace root. Select **Clone demo**. The client creates the `demo` directory and selects it when ready. An existing directory is never replaced.

Choose up to 32 trusted public repositories. Names start with a letter or digit and use up to 48 letters, digits, underscores or hyphens. Use direct HTTPS addresses without credentials, query strings or redirects. The client clones the default branch without tags or submodules. The checkout retains the remote. Inspect the directory locally if the transfer fails or exceeds two minutes.
