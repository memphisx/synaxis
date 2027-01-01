[Manual](../README.md#everyday-use) / Everyday use

# Structured chat

Run prompts with typed tool events and follow-up turns on supported CLI versions.

[Structured chat and one-shot prompts](#structured-chat-and-one-shot-prompts) · [Slash commands](#slash-commands) · [Read messages and tool output](#read-messages-and-tool-output) · [Retry or continue a turn](#retry-or-continue-a-turn) · [Forking chat](#forking-chat) · [Claude Code permission cards](#claude-code-permission-cards)

## Structured chat and one-shot prompts

For Codex, choose **Profiles → Check sign-in**. After confirmation, Synaxis asks the profile’s local Codex App Server for visible models and usage windows. The most recently checked profile gets model suggestions under **New session → Model and reasoning**. Usage is a snapshot at check time. Run the check again to refresh it. An unavailable catalogue or quota does not prevent launching a session.

At startup the client checks CLI help in a temporary home. New session shows quoted model examples from the model option and recent successful model selections on the same client, harness and profile. You can type a model ID or leave it blank. These hints cannot verify account access. Restart the client after upgrading a CLI. Synaxis uses standard effort levels when a CLI advertises the flag without enumerating levels, and keeps legacy options when help is unavailable. Extended effort levels require an explicit client report.

On the web and Android, **New session** selects **Structured chat** for Codex, Claude Code and streaming Hermes on supported clients. Older Hermes versions offer **Run one prompt and exit**. Enter one prompt of at most 4096 UTF-8 bytes and optionally select a model. The model and reasoning effort must be supported by the installed CLI and provider. Keep secrets out of prompts. Launches outside Codex App Server pass them as process arguments. Existing interactive launches keep their terminal behavior.

- [Codex](https://developers.openai.com/codex/noninteractive/) uses JSON events for messages, command output, file changes and available token totals.
- [Claude Code](https://code.claude.com/docs/en/headless) uses streaming JSON for assistant messages, tools and available token and cost reports.
- [Hermes](https://hermesagent.com/docs/reference/cli-commands) is probed with `chat --help` at client startup. Where available, Synaxis uses `--format stream-json` for live replies, tool events and final token counts, `--resume` for follow-ups, and `--usage-file` for estimated USD cost. The temporary report is removed after the run. Restart the client after upgrading Hermes.

Hermes v1.1.2 also returns local gateway session IDs. Synaxis accepts these for follow-ups. The gateway rejected `--image` in a structured CLI test even though its help advertised that option, so the Hermes image picker stays disabled.

### Claude model choices

When the installed Claude Code CLI supports bare mode and structured input, the client asks it for available model aliases during startup. This uses a temporary profile and sends no prompt. The list describes CLI choices. Your selected account may only have access to some of them. Older clients can still use the optional model field.

### Streaming Codex replies

When the client detects Codex App Server with standard input support, individual chats use it by default. Prompts travel over a private pipe. Replies appear as they arrive, followed by any reported context use and token counts. Synaxis displays summaries supplied by Codex and discards raw reasoning. Delegations continue to use the noninteractive CLI.

Enable **Review Codex permission requests** to see commands and proposed patches in the conversation and Approvals. Connected operators can read the arguments. Each decision applies once. Unreviewed requests expire after four minutes. With review off, Synaxis declines requests needing approval. The provider’s existing permissions still apply.

If the CLI cannot complete a streamed turn, inspect the workspace before retrying. Synaxis never resends the prompt automatically. Turn off **Stream replies with Codex App Server** on a new launch to use the JSON event stream from `codex exec`.

## Slash commands

In an existing structured conversation, type `/` or tap the slash beside the composer. Type a few letters to filter the list. Select a command, add any arguments and send. Keep attachments in a separate message. A command that goes to the provider uses a follow-up turn, so wait for the current turn to finish.

For **Claude Code** and **Codex**, select `/model` and pick a model or send `/model <id>`. The header shows the pending choice. Your next message applies it to the conversation. Use `/model default` to remove the override. Selecting a model alone makes no provider request. Use `/new` to prepare a separate conversation with the current launch settings.

- **Claude Code** supplies the command list, including project and plugin commands. The menu excludes commands Claude marks as terminal-only. Remote Control (`/rc`) requires a Claude version and environment that offers it in structured mode. Try `/context` for a breakdown or `/usage` for account limits. The header shows task progress, context and quota windows when reported. An ≈ marks an estimate from the last model input including cached tokens. Maximum output is a per-response limit.
- **Codex App Server** supports `/review` for uncommitted changes or `/review <instructions>` for a custom review, `/compact`, `/rename <name>`, and `/fork`. Use `/goal` to inspect a goal, supply an objective to set it or use `pause`, `resume` or `clear`. Run `/skills` to populate the menu and invoke a skill with `/<skill-name> <arguments>`. Synaxis resolves the skill on the client. Use `/status` or `/usage` for rate limits. The commands `/models`, `/apps`, `/mcp`, `/plugins`, `/hooks`, `/experimental` and `/permissions` list provider information. Availability depends on the installed App Server.
- **Hermes ACP** supplies its own menu and handles commands, including `/model`, in the gateway. Plain one-shot Hermes and Codex exec lack these command interfaces.

Update the client and control plane together. Older clients can treat commands as ordinary prompts, so the updated server rejects command launches on those clients.

## Read messages and tool output

Use **Find in chat** to filter retained messages and tool output. **Export chat** downloads plain text, including tool details and prompts that may be sensitive. With a filter applied, **Export matches** includes only the matching messages. **Reuse prompt** fills an empty draft. **Edit as new** prepares a separate launch for review without sending it.

For the live stream, this tab retains up to 256 KiB of structured output per turn. A fresh page initially receives up to 32 KiB per turn. With [full conversation history](resume.md#full-conversation-history-on-another-device) enabled, the owner dashboard then loads completed turns from the online client. Chat flags partial history and merges matching reconnect snapshots without duplicating text. Unsupported events, partial records and records larger than that window may be absent. Switch to Terminal to inspect raw output. Reported usage is per run and is not a billing ledger. Dashboard-launched delegated tasks can also opt into these output options.

When Claude Code advertises partial messages, Chat displays text as it arrives and replaces the preview with the complete response. Claude edit and write requests are proposals. Check the tool result and Git diff before assuming a change applied. Codex file events show each reported path and any supplied patch. Switch to Terminal for the raw stream.

## Retry or continue a turn

**Retry last prompt** starts a separate session after confirmation. It reuses only the latest prompt, including inserted text, and the original client, profile, workspace, model, review settings and resource limits. Earlier turns and exit watches stay with the original session. Retrying can repeat changes and incur costs. This option requires a recent prompt retained in the current tab and an available profile.

After a successful structured turn, send a follow-up from Chat if the client recognized a provider conversation ID. Each follow-up launches a new process with the original client, profile, workspace, model, effort and current resource limits. The client passes an explicit conversation ID to `codex exec resume` or the `--resume` flag of Claude Code or Hermes. Provider-side retention and CLI support are required. A failed continuation may require a fresh session. Delegated tasks and text-only Hermes runs stay single-turn.

See [Reviewing work in chat](review.md) for selecting multiple documents and images, comparing edits, previewing artifacts and queuing prompts. Attachment support depends on the client and provider. Automatic retry is unavailable for messages with attachments.

In a new structured prompt or a resumable follow-up, choose **Attach text file** to preview a local UTF-8 file. **Insert into prompt** includes its filename and text in the editable draft. Review the contents for secrets before sending. Tabs expand to four spaces. The entire message including formatting must fit within 4096 UTF-8 bytes. Files are sent inline as part of the CLI prompt. This feature does not copy files into a remote workspace.

While the provider works you can draft the next message. Send it when the conversation is **Ready**. On touchscreens Enter inserts a line break and the arrow sends. On desktop use Enter to send or Shift+Enter for a new line. If you scroll up, **↓ Latest** returns to live output.

Chat keeps retained turns together in one session tab. The dedicated conversation link updates to the latest turn when you send a follow-up. Terminal and History show each turn separately. Only the latest resumable turn accepts a follow-up. The browser keeps the last 30 submitted structured prompts in tab memory. Refreshing clears them. Eviction removes a continuation link. By default restarting the client removes all links. Provider CLIs may store conversations in their own profile directories.

## Forking chat

Clear search in a finished structured conversation and choose **Fork here** under a reply. The available actions depend on the provider and the retained history.

| Provider | Where the new branch starts |
| --- | --- |
| Codex App Server | **Fork in Codex** creates a provider thread through the selected completed turn. Clear the draft, attachments and queue first. |
| Claude Code | Enter the first message for the new branch. The client resumes through the selected assistant message and forks the session. This requires a retained message ID and a CLI with `--fork-session` and `--resume-session-at` support. |
| Hermes ACP | On the latest reply, enter a new message to branch from the current session. The adapter must advertise `session/fork`. |
| Synaxis API | On the latest reply, enter a new message to copy the recent context held by the client into an independent conversation. The client retains up to 12 messages. |

For Claude, Hermes and Synaxis API, **Send on new branch** runs the first prompt immediately. The new tab shows activity from the branch onward. **← Original** returns to the source turn while it remains on the client. The original conversation can continue independently. Both sessions share a working directory, so changes on disk affect both. Use [checkpoint comparisons](review.md) to review those changes.

**Prepare new session** works with retained text across providers, including older replies without native branching. Edit the prompts and answers, remove private information and add the next request. This opens the launch form without sending anything. Change the directory for filesystem isolation. The draft excludes tool events and later replies and must fit in 4096 UTF-8 bytes.

## Claude Code permission cards

Enable **Review Claude permission requests** for a structured Claude Code launch. Synaxis supplies a per-run [PermissionRequest hook](https://code.claude.com/docs/en/hooks#permissionrequest) via the CLI settings flag. When Claude invokes it, open **Sessions** or **Approvals**, review the tool name, working directory and full argument JSON, then choose **Allow once** or **Deny**. The choice is scoped to the request and session. The hook denies invalid or overlapping requests and unanswered requests time out after four minutes. No persistent permission rules are created.

Use this only on trusted connections. Arguments can include sensitive file contents and commands. Connected operators receive the live request. The history record retains up to 32 observed decisions per session with tool, outcome and timestamp, excluding the request arguments. A connection outage can prevent a decision reaching the client. Check the session before repeating an action.

Provider configuration and CLI version determine which requests generate hooks. Already permitted tools may run without review, and other prompts may still require Terminal. The cards are an optional interaction channel, not a sandbox. Synaxis does not change the provider's permission mode.

For snapshots and restart recovery, see [resume a conversation](resume.md).

## Review a Hermes prompt in Terminal

When a structured turn ends with a recognized Hermes session ID, choose **Resume in Terminal** to open the same conversation interactively. This also works for failed turns that returned a valid ID. Review any pending question or approval inside Hermes. Synaxis does not submit the original message again or answer the prompt automatically.

The interactive session inherits the profile, working directory, resource limits and runtime limit. After the terminal starts, continue there. The earlier chat remains available for reading. This action is available only while the client retains the turn and its installed CLI supports resume.

### Interactive Hermes chat

On clients with the Hermes ACP adapter and its optional dependencies installed, set `SYNAXIS_HERMES_ACP=1` before starting the client or installing the service. Choose Hermes and the profile's default model. **Interactive Hermes chat and approvals** uses the [Agent Client Protocol](https://agentclientprotocol.com/protocol/v1/prompt-turn) over local stdio. Answer a question, select the requested choices or skip it. A tool card offers a one-time decision. Synaxis never chooses a persistent approval. Questions and tool inputs can appear on connected dashboards.

Disable the toggle for finite stream-json turns. Custom model overrides and delegated tasks continue to use that path. If ACP stops, check the adapter installation and the original conversation before retrying. Synaxis does not resubmit a potentially executed prompt. To reopen an existing session choose **Resume conversation** and enter its explicit Hermes session ID.
