[Manual](../README.md#everyday-use) / Everyday use

# Resume a conversation

Find existing provider threads, share a local terminal or recover a saved conversation.

[Find open Codex threads](#find-open-codex-threads) · [Open provider conversations](#open-provider-conversations) · [Share a local terminal](#share-a-local-terminal) · [Save a local snapshot](#save-a-local-snapshot) · [Optional conversation recovery](#optional-conversation-recovery)

## Find open Codex threads

Open **Sessions**, select the client, then expand **Codex on this machine**. The client checks the shared Codex daemons of its managed and locally linked profiles every five seconds. To include the usual `~/.codex` directory, use **Profiles → Link an existing profile → Use system default** or run `synaxis -client desk -server http://control-plane.local:8080 -link codex personal` on the client. Use the same server URL as the running client. Linking also allows operators to launch sessions with that account.

The list shows up to 100 threads loaded in memory, including idle ones. It can include subagents. It does not count terminal windows, discover private app servers or search unrelated home directories. The list shows the profile, state and time. Owners also see a thread title and the last folder name when reported. The inventory omits prompt previews, full paths and turns. Opening the conversation makes its terminal output visible under the same dashboard permissions as other sessions.

Select **Open** for a working thread or **Resume** for an idle one. A matching running terminal is reused. Otherwise the client opens the exact thread with `codex --remote unix:// resume <thread-id>` in the selected profile. This needs an updated worker and a Codex CLI supporting the shared Unix endpoint. There is no second picker or automatic prompt. Coordinate input with the original terminal. Closing the browser view leaves the managed terminal running. Limits and monitoring apply to that terminal process, not the shared Codex daemon. A client enforcing a workspace root rejects missing or out-of-scope working directories.

This requires a shared local [Codex app server](https://learn.chatgpt.com/docs/app-server) with the default Unix socket and `thread/loaded/list` support. Tested with Codex CLI 0.180.0. The panel disappears when no threads are loaded. Incomplete results display a warning.

## Open provider conversations

In **New session**, choose Codex or Claude Code, the original profile and the original project directory. Under **Conversation**, choose one of these options.

- In **Terminal** mode, **Resume conversation** opens the provider's interactive picker. Supply a conversation UUID to resume directly. With **Structured chat**, supply both the UUID and your next prompt. Prior messages remain with the provider.
- **Browse provider sessions** launches `codex agents` or `claude agents` in the terminal. Available sessions and actions depend on the installed CLI.
- **Attach background session** runs `claude attach ID` on versions supporting Claude background sessions. Use the background ID, which can differ from a conversation UUID.

Close other writers before resuming. The worker blocks simultaneous explicit opens of the same ID for the same tool and profile. It cannot detect all sessions opened independently, through a picker or through another alias. Synaxis monitors and limits the launched process group. A separately running background agent can continue after that terminal exits. An ordinary foreground terminal started outside Synaxis has no general attachment interface.

## Share a local terminal

Update the client and control plane together. Restart the client once after existing sessions finish. Local run and attach are enabled by default in builds after v0.11.0. Disable them with `-local=false` at startup or service installation. Only run one instance of each client. Programs under the same OS account can use its private socket. Dashboard users with session access can see terminal activity.

In **Profiles**, select the client, harness and a managed or linked profile. Choose **Make CLI default**. Repeat for each tool. The client keeps the selection for that control plane across restarts. It applies to future local launches. Clear or change it before renaming or archiving that profile.

From your project directory, run one command.

```sh
synaxis run codex
synaxis run claude
synaxis run hermes
```

The session appears on the dashboard. Both interfaces control the same terminal. **Ctrl+]** detaches without stopping the job. Stopping the client ends its managed sessions. The client retains up to 32 KiB of recent output for reconnection.

| Command | Effect |
| --- | --- |
| `synaxis list` | Show local clients, connection state, configured profiles and running interactive sessions. |
| `synaxis attach SESSION_ID` | Reconnect using the ID printed at launch or listed locally. |
| `synaxis run codex -profile ext-personal` | Use a different profile for one session. |
| `synaxis run claude -client desk` | Select a client when more than one is connected. Add `-server URL` if the name is shared. |

Flags can go before or after the tool name. A profile flag overrides `SYNAXIS_PROFILE`, then the dashboard selection, then the managed profile named `default`. If a selected profile disappears, choose another in Profiles. Synaxis stops the launch to avoid switching accounts. The optional `SYNAXIS_CLIENT` and `SYNAXIS_SERVER` environment variables narrow discovery. Unset them to use automatic selection.

On v0.11.0, start the client with `-local` and specify the connection explicitly, for example `synaxis run -client desk -server http://control-plane.local:8080 -profile ext-work claude`.

Provider modes are available through `-open resume`, `-open agents` and `-open attach` with `-conversation ID` where required. Local starts observe client capacity, maintenance and workspace restrictions. When spending thresholds require server admission, launch on the dashboard and attach locally. Interactive sessions use the existing history, watch and supervision controls. Structured runs and machine shells cannot be attached through this socket.

## Save a local snapshot

**Save snapshot** copies the visible chat export into an editable preview. Review it and remove sensitive content manually. The browser encrypts up to 256 KiB with a separate passphrase and stores the snapshot locally for 1, 7 or 30 days. This requires HTTPS or localhost. Open **History → Local snapshots** on the same browser and origin to unlock, search lines, export visible text or delete a snapshot. Exported files are plaintext and outside retention controls.

If the original client is unavailable, choose another client and a structured session in **New session**. Use **Recover from snapshot** to unlock a copy, filter lines and append the visible text to the draft. Review the destination, prompt and workspace before sending. The combined prompt must fit in 4096 UTF-8 bytes. Local files, provider state and task approvals stay with the original workspace.

These copies stay on the device across operator sign-outs. People sharing the same browser profile can see expiry dates and delete copies. The dashboard checks expiry at startup, periodically while running and on access. A closed dashboard cannot clean up storage until reopened. Clearing site data deletes all snapshots. There is no passphrase recovery for these browser snapshots.

## Optional conversation recovery

For a dedicated client, set `SYNAXIS_RESUME_KEY_FILE` to the absolute path of a private file containing a separate 32-byte random key as 64 hexadecimal characters. Create it once in an existing private directory and keep a backup separate from the state. Keep the same path when installing the user service.

```sh
mkdir -p "$HOME/.synaxis"
export SYNAXIS_RESUME_KEY_FILE="$HOME/.synaxis/resume.key"
(umask 077; set -C; openssl rand -hex 32 > "$SYNAXIS_RESUME_KEY_FILE")
```

The client encrypts continuation metadata for up to 12 retained structured turns using AES-256-GCM. The file at `~/.synaxis/resume-NAME.json` is bound to the client name and server URL. It contains provider session identifiers, launch settings and numeric usage. By default prompts, terminal output and authentication files are excluded. By default a client restart restores eligible links saved within seven days, subject to installed tools, resource mode and provider retention. Pick a recovered session and send a follow-up. The client never replays a prompt automatically. Running processes cannot be recovered this way. Codex and Claude Code save a continuation link when they report a valid thread ID. After a client interruption, check for unfinished work and other active writers before sending a new prompt. Hermes reports its ID after successful completion. Recovery requires a managed profile and the original workspace.

For optional encrypted recording, set `SYNAXIS_RESUME_RECORDING=1` alongside the recovery key before starting or installing the client. Each eligible turn retains the most recent 32 KiB of structured CLI output, a parent link and its latest permission decision. Earlier retained turns in a chain are read-only. During generation the worker refreshes the recording as output arrives at most once per ten seconds after the initial checkpoint. The recording may include sensitive model replies, echoed text, file contents and tool results. Restored output is visible to dashboard users with session access. Synaxis does not add the original prompt or record interactive shells. Restarting with the key configured and recording disabled discards recorded content at restore.

### Extended local transcripts

Set `SYNAXIS_RESUME_TRANSCRIPT=1` with the recovery key before starting the client or installing its service. This opts into encrypted recording and adds the original prompt, the last 256 KiB of event data and up to 64 permission decisions per eligible turn. These additional fields stay on the client. The dashboard still receives the normal replay window. The archive records that an image was attached and omits the image input itself. Provider output can contain private text, identifiers or tool results.

With `SYNAXIS_RESUME_KEY_FILE` set in your shell, list the retained turns and inspect one as JSON.

```sh
synaxis archive
synaxis archive TURN_ID
```

For an offline client or multiple local clients, specify `-client NAME -server URL` before the turn ID. The command writes plaintext to standard output. Keep exports private. Disabling extended transcripts drops those fields on the next restore or checkpoint. Keep `SYNAXIS_RESUME_RECORDING=1` if you still want the shorter recording.

### Retention

Set `SYNAXIS_RESUME_LIMIT` to keep the newest 1–12 links and `SYNAXIS_RESUME_MAX_AGE` to a duration from `1m` to `720h` (default `168h`). Set these before starting the client or installing its service. Recovery filters the file during restore and checkpoint writes. Lowering either setting can permanently drop older links from the file. These settings do not end active sessions.

Keep the client name, server address and key stable. A mismatch stops startup to protect the existing file. Stop the client before moving or discarding its recovery file. Unsetting the environment variable disables future saves but leaves that file in place. This option covers only the client continuation file. Control-plane history, the task board and providers have separate storage policies.

### Full conversation history on another device

Set `SYNAXIS_CHAT_HISTORY=1` together with `SYNAXIS_RESUME_TRANSCRIPT=1` and the private recovery key file before starting the client or installing its service. Only enable this if the dashboard owner should be able to read recorded user prompts and raw structured output. The local archive setting alone keeps transcripts local.

When the client is online, opening a completed structured chat as the owner retrieves its encrypted recording from the client in pages. Following the parent chain can recover older turns after they leave the session list. The client stores encrypted pages beside the recovery file in its `.chat` directory. The age limit follows `SYNAXIS_RESUME_MAX_AGE`, seven days by default. The number of resumable sessions remains governed by `SYNAXIS_RESUME_LIMIT`. Allow disk space for the full output. Images, terminal sessions, delegated work and earlier unrecorded conversations are excluded. Use HTTPS outside a trusted LAN.

To read a saved conversation after it leaves the live session list, open **History**, expand the session and choose **Read conversation**. The client must be online. A saved history entry can outlive the encrypted recording.

### Select a Claude Code session

In **New session**, choose the original machine and Claude Code profile. Choose **Attach background session** in Terminal or **Resume conversation**. Synaxis asks [Claude Code for its session list](https://code.claude.com/docs/en/agent-view) on demand. Select a row to fill the appropriate ID and review the workspace before launching. A foreground session can be listed without a background attachment ID. Sessions with active writers should be attached or left running instead of resumed in parallel.
