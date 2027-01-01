# Reviewing work in chat

Open a structured conversation. Use **Changes** to inspect what the agent reported, **Activity** to follow commands and plans, and **Usage** to check available resource samples and provider totals. Missing provider events mean the information is unavailable. A proposed edit can differ from the actual working tree.

## Find and compare conversations

In structured chat, open **Conversations**. **Chats** searches available prompts, retained replies and tool output across connected clients. Titles use the session label or the opening text. Summaries use an excerpt of the latest retained answer. The list does not fetch every archived transcript. **Branches** shows the retained source turns and forks. Select a turn to inspect it.

- **Handoff** prepares a new session using the prompts and replies available in the current conversation. Review and edit the text before choosing a destination. A handoff over 4096 bytes uses a text attachment on supported clients, up to 960 KiB. It excludes credentials, provider state, file attachments and tool events. Review the text for sensitive information. The original session stays available.
- **Parallel** starts two to four independent sessions with the same prompt. Choose existing session settings or a client profile. Confirm each destination, working directory and model. Each launch is billable independently. Use separate checkouts if multiple agents will edit code.
- **Results** shows replies and launch errors together. Compare a pair line by line or open a conversation to continue it. Check each result before retrying a failed batch.

The chat initially renders the newest 80 messages. **Load earlier messages** expands the view. Search and export include the retained messages outside the visible window. **Usage** shows totals with the number of contributing turns. Quota windows come from session events or the latest matching profile check. Estimates and provider-reported costs are listed separately.

## Send context

Type `@` to see available references. You can quote selected lines into your draft, attach a workspace file, or choose files from your device. Review the selection before sending. Attachments pass through the control plane to the provider, which may retain them. Reattach files when repeating a prompt.

| Structured session | UTF-8 text | PNG and JPEG | PDF |
| --- | --- | --- | --- |
| Claude Code with stream input | Yes | Yes | Yes |
| Codex app server | Yes | Yes | No |
| Codex exec, Hermes ACP and Synaxis API | Yes | No | No |

Choose a model that understands the selected format. The browser prepares up to eight files totaling about 960 KiB per message. Images up to 12 MiB become JPEGs up to 1600 pixels on the longest side and 384 KiB each. Folder and ZIP selection happens locally. Review the contents for sensitive information. Attaching a document supplies context without creating a workspace file.

While a turn runs, queue up to eight plain prompts. Each prompt has a 4096-byte limit. Keep the conversation open. A queued prompt waits for a successful, resumable turn and an empty composer. Check the last action after a disconnect or send error before resuming. By default reloading the tab discards the queue.

On HTTPS or localhost, open **Search and export → Save drafts** to enable encrypted storage for this conversation on this browser. Use a passphrase of at least 12 characters and keep it somewhere safe. After reopening a chat, unlock drafts with the same passphrase. Restored queues stay paused. Clear an existing draft first to avoid overwriting it. Storage covers unsent prompts, prepared attachments and queued text, up to 3 MiB across chats. Sent attachments remain in the current tab by default. For reuse after reload, open **Drafts unlocked** and enable **Save recent sent files encrypted**. This keeps up to eight subsequent files (960 KiB combined) with the latest turn within the same storage limit. Select a filename to attach it again. Turning this off clears the saved file history for that chat. **Delete saved drafts** removes all saved conversations’ drafts from this browser.

## Review files and changes

For remote file access, set these environment variables on the **client** before starting it or installing its service. Choose a dedicated directory containing only projects you trust the operator to read.

```sh
export SYNAXIS_WORKSPACE_ROOT=/absolute/path/to/projects
export SYNAXIS_WORKSPACE_STRICT=1
export SYNAXIS_CHAT_FILES=1
export SYNAXIS_WORKSPACE_GIT=read
```

Start a session in a project under that root. **Files** browses the session directory, with up to 256 entries per folder and 128 KiB per text file. Hidden paths, symlinks and some key formats are excluded. Ordinary source files can still contain secrets.

Use **Search tracked files** from a Git root to look for a literal phrase across visible tracked text files. Search ignores case and stops at 80 hits, 2,048 scanned files, 32 MiB or four seconds. Select a match to open the line and quote it. For small PNG, JPEG, WebP and PDF files, select the generated file directly in **Files**. The preview limit is 128 KiB. PDF pages render in the browser.

With Git access enabled, compare tracked changes against HEAD or a local branch in the repository root. Switch between unified and split views, select a line and add a comment to your draft. Mark files reviewed as you go. Use **Compare** to check another retained reply or **Ask another agent** to prepare a delegation for review.

## Save and restore

Use **Save version** before asking for an edit. Reopen the file afterwards and compare the two versions. Saved views live in the browser tab. Download a copy for longer retention.

For a larger change, open **Saved** at the Git root and choose **Capture project checkpoint** before the next turn. Select **Check for changes** afterwards. Open a changed path to compare it with the checkpoint. Unavailable paths include deleted files. The client keeps the last two checkpoints across projects in memory for up to one hour. Manual checkpoint references belong to the current browser tab.

Set `SYNAXIS_CHAT_AUTOSAVE=1` alongside the client settings above to attempt capture before each structured launch. Check **Saved** for the capture time and skipped count. A missing Git root or failed capture leaves the turn running without a checkpoint. For important changes, confirm a manual checkpoint or Git commit first.

Each checkpoint reads up to 1,024 tracked text files and 16 MiB of content. Check the skipped count. Untracked files, subsequently created files, hidden files, symlinks, binaries and files over 128 KiB are outside the comparison. Capture reads files sequentially, so wait for external writers to finish. A tracked path listing above 128 KiB prevents capture.

Optional `SYNAXIS_CHAT_RESTORE=1` enables confirmed restoration. Choose **Restore this hunk** on a comparison header to reverse just that section, or **Restore earlier version** for the whole file. After each restore, compare again before selecting another hunk. Both operations replace the file on disk. The client remembers the last 32 file reads for up to an hour in memory. Both versions must still be available and the current contents must match the reviewed file. Restore requires a writable, singly linked regular file owned by the client user. Replacement may lose extended metadata. Keep Git backups for project-wide recovery.

## Preview artifacts

Open **Artifacts** to inspect code blocks, diagrams, structured data or static markup. For a trusted development server, set `SYNAXIS_CHAT_PREVIEW_PORT` on the client to a dedicated loopback port serving HTML at `/`. Sessions with access can see that same endpoint. This live preview refreshes the HTML with scripts disabled. Avoid pointing it at private admin services.

For a self-contained HTML reply or workspace file, review **Raw source**, then turn raw view off and choose **Run interactive preview**. Confirm **Run once** only for code you trust. The separate sandbox allows inline JavaScript without access to the Synaxis page. External scripts and fetch requests are blocked. A script can still navigate its own frame or consume browser resources. **Stop preview** discards that frame and its state.
