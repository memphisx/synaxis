[Manual](../README.md#everyday-use) / Everyday use

# Chat and terminal

Launch a session, switch views and monitor a second run alongside it.

[Start a session](#start-a-session) · [Switch views](#switch-views) · [Send input](#send-input) · [Continue working](#continue-working)

![A Codex session in Terminal with live CPU and memory graphs, using sample data](../images/session.png)

## Start a session

Choose **New session** from Overview or Sessions to review the client, harness, isolated profile, resource limits and available exit alerts. On updated clients, **Working directory** accepts an existing absolute path on that machine, including spaces. Leave it blank to inherit the client's launch directory. Paths are passed directly to the process without shell expansion. Missing or inaccessible directories fail the launch. The working directory is independent of profile storage and does not restrict filesystem access.

New Codex and Claude Code sessions default to [Structured chat](structured.md) on supported clients. Enter your first message and select **Start session**. Use **Open conversation** for a dedicated page or stay in Sessions to keep the resource panel visible.

## Switch views

**Structured chat** reads provider JSON directly. Expand a tool call to inspect its output. **Terminal** shows the raw event stream for the selected turn. Switching views leaves the provider process running.

Choose **Terminal** at launch for interactive provider menus or an existing live terminal. On these sessions Chat mirrors rendered output, so redraws or echoed prompts can repeat text. Shell sessions always use Terminal.

On **Sessions**, select a client and switch between its sessions using the horizontal tabs. The details panel shows CPU and resident memory with independent scales and peak values. Charts keep the last two minutes of reports in browser memory, grouped into two-second intervals. Offline and completed sessions retain their last samples until reload or session removal. On phones the panel appears below the conversation or terminal.

Choose **Split view** to watch a second session from any reporting client beside your active session. The monitor displays read-only terminal output and stacks below your session on narrow screens. All input stays with the main session. Leaving Sessions clears the monitor selection.

**Fit width** resizes the session PTY to the current terminal panel (24–240 columns, 30 rows). This affects every operator attached to that session. Use it again after rotating a phone or switching displays.

## Send input

On touch devices and narrow screens, interactive terminals include Esc, Tab, arrows and Enter below the terminal. Scroll the key row horizontally if needed. The controls send input directly to the active session and are disabled while disconnected. In mobile navigation, **More** moves focus to additional pages. Escape closes the menu and restores focus.

On supported browsers in a secure context (HTTPS or localhost), choose **Dictate** beside a new structured prompt or in Chat. **Start microphone** requests browser speech recognition in the browser language. The browser may send audio to its speech service. Avoid sensitive information. Review or edit the transcript, then choose **Add to draft**. Sending still requires your normal action. Leaving the view or hiding the tab cancels active dictation. On plain LAN HTTP or unsupported browsers, you can use the microphone on your device keyboard if available.

In Chat, Enter sends and Shift+Enter inserts a newline. Multiline sends require bracketed paste support. Each message is limited to 4096 UTF-8 bytes. Each session keeps its draft and up to 30 sent chat turns in page memory until reload or session removal.

## Continue working

[Resume an existing conversation](resume.md) · [Use structured chat](structured.md) · [Set resource limits](../operations/resources.md)

## Record terminal output

In the browser, open an interactive session in **Terminal** and choose **Record output → Start recording**. Only owners see this action. Choose **Stop recording → Save recording** to download an [asciicast v2](https://docs.asciinema.org/manual/asciicast/v2/) file for playback. **Discard** clears the tab’s copy.

Recording starts with the next output. It includes terminal size changes and anything the process echoes, which can include sensitive text. Synaxis does not record keystrokes separately or upload the recording. An output gap, the end of the session, 4 MiB or 50,000 lines stops capture. Save before changing sessions, switching views or leaving the page.
