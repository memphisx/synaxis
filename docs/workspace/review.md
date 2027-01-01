# Reviewing work in chat

Open a structured conversation. Use **Changes** to inspect what the agent reported, **Activity** to follow commands and plans, and **Usage** to check available resource samples and provider totals. Missing provider events mean the information is unavailable. A proposed edit can differ from the actual working tree.

## Send context

Type `@` to see available references. You can quote selected lines into your draft, attach a workspace file, or choose files from your device. Review the selection before sending. Attachments pass through the control plane to the provider, which may retain them. Reattach files when repeating a prompt.

| Structured session | UTF-8 text | PNG and JPEG | PDF |
| --- | --- | --- | --- |
| Claude Code with stream input | Yes | Yes | Yes |
| Codex app server | Yes | Yes | No |
| Codex exec, Hermes ACP and Synaxis API | Yes | No | No |

Choose a model that understands the selected format. The browser prepares up to eight files totaling about 960 KiB per message. Images up to 12 MiB become JPEGs up to 1600 pixels on the longest side and 384 KiB each. Folder and ZIP selection happens locally. Review the contents for sensitive information. Attaching a document supplies context without creating a workspace file.

While a turn runs, queue up to eight plain prompts. Each prompt has a 4096-byte limit. Keep the conversation open. A queued prompt waits for a successful, resumable turn and an empty composer. Check the last action after a disconnect or send error before resuming. Reloading the tab discards the queue.

## Review files and changes

For remote file access, set these environment variables on the **client** before starting it or installing its service. Choose a dedicated directory containing only projects you trust the operator to read.

```sh
export SYNAXIS_WORKSPACE_ROOT=/absolute/path/to/projects
export SYNAXIS_WORKSPACE_STRICT=1
export SYNAXIS_CHAT_FILES=1
export SYNAXIS_WORKSPACE_GIT=read
```

Start a session in a project under that root. **Files** browses the session directory, with up to 256 entries per folder and 128 KiB per text file. Hidden paths, symlinks and some key formats are excluded. Ordinary source files can still contain secrets.

With Git access enabled, compare tracked changes against HEAD or a local branch in the repository root. Switch between unified and split views, select a line and add a comment to your draft. Mark files reviewed as you go. Use **Compare** to check another retained reply or **Ask another agent** to prepare a delegation for review.

## Save and restore

Use **Save version** before asking for an edit. Reopen the file afterwards and compare the two versions. Saved views live in the browser tab. Download a copy for longer retention.

For a larger change, open **Saved** at the Git root and choose **Capture project checkpoint** before the next turn. Select **Check for changes** afterwards. Open a changed path to compare it with the checkpoint. Unavailable paths include deleted files. The client keeps the last two checkpoints across projects in memory for up to one hour. Closing the tab loses the references.

Each checkpoint reads up to 1,024 tracked text files and 16 MiB of content. Check the skipped count. Untracked files, subsequently created files, hidden files, symlinks, binaries and files over 128 KiB are outside the comparison. Capture reads files sequentially, so wait for external writers to finish. A tracked path listing above 128 KiB prevents capture.

Optional `SYNAXIS_CHAT_RESTORE=1` enables confirmed restoration. Choose **Restore this hunk** on a comparison header to reverse just that section, or **Restore earlier version** for the whole file. After each restore, compare again before selecting another hunk. Both operations replace the file on disk. The client remembers the last 32 file reads for up to an hour in memory. Both versions must still be available and the current contents must match the reviewed file. Restore requires a writable, singly linked regular file owned by the client user. Replacement may lose extended metadata. Keep Git backups for project-wide recovery.

## Preview artifacts

Open **Artifacts** to inspect code blocks, diagrams, structured data or static markup. For a trusted development server, set `SYNAXIS_CHAT_PREVIEW_PORT` on the client to a dedicated loopback port serving HTML at `/`. Sessions with access can see that same endpoint. This live preview refreshes the HTML with scripts disabled. Avoid pointing it at private admin services.

For a self-contained HTML reply or workspace file, review **Raw source**, then turn raw view off and choose **Run interactive preview**. Confirm **Run once** only for code you trust. The separate sandbox allows inline JavaScript without access to the Synaxis page. External scripts and fetch requests are blocked. A script can still navigate its own frame or consume browser resources. **Stop preview** discards that frame and its state.
