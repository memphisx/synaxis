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

Optional `SYNAXIS_CHAT_RESTORE=1` enables confirmed whole-file replacement. The client remembers the last 32 file reads for up to an hour in memory. Both versions must still be available and the current contents must match the reviewed file. Restore requires a writable, singly linked regular file owned by the client user. Replacement may lose extended metadata. Keep Git backups for project-wide recovery.

## Preview artifacts

Open **Artifacts** to inspect code blocks, diagrams, structured data or static markup. For a trusted development server, set `SYNAXIS_CHAT_PREVIEW_PORT` on the client to a dedicated loopback port serving HTML at `/`. Sessions with access can see that same endpoint. Preview refreshes the HTML with scripts disabled. Avoid pointing it at private admin services.
