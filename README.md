# Synaxis

Synaxis is a LAN control plane for managing AI coding agents across multiple machines from one dashboard. One Go binary runs in server or client mode. The server serves a Vue 3 and Quasar dashboard themed with [Etesian Design](https://github.com/Etesian-design/design). Clients open outbound WebSocket connections and launch installed CLI tools in 100 × 30 pseudo-terminals. The browser renders terminal bytes with xterm.js.

See the [roadmap](ROADMAP.md) for release checks and planned features.

## High availability

For multiple control-plane replicas, use the [Docker Swarm guide](deploy/HA.md) and [stack recipe](docker-stack.yml). Each replica serves requests directly using shared PostgreSQL state. Existing PostgreSQL deployments require an offline migration with a verified backup before enabling this version. Rolling replacements can briefly interrupt sockets. Client-side harnesses continue running. Unacknowledged interactive launches, task launches and stops can be delivered after failover to the same worker process.

For Kubernetes, see the [installation and upgrade guide](deploy/KUBERNETES.md) and [three-replica manifest](deploy/kubernetes.yaml).

## First sign-in

Open Synaxis and create your operator account with a username and a password of at least 12 characters. **The first successful setup gets control of all clients.** Keep access restricted to the person performing setup until it finishes. Setup creates a single owner. New installations need no operator key. Worker registration uses separate client keys and can be configured later.

Sign in with your username and password on subsequent visits. The browser keeps its session token in memory. Sign out to revoke it. Sessions expire after 12 hours. The standalone server stores the salted password hash in `.operator.json` in its history volume. PostgreSQL replicas share the account and active sign-ins. Keep the account store in backups.

In **Settings → Operator access**, the owner can add up to 32 named accounts and API keys in total. Viewers can see all dashboard data, including terminal output, project notes and Git previews. Reviewers can also approve or reject pending tasks and decline questions. Approval can release work to an MCP client. Only the owner can edit instructions, run commands, manage accounts or answer tool permission requests. Share access only with people trusted to see the entire workspace.

Removing an account blocks subsequent requests and disconnects active dashboard streams on their next authorization check. Existing local exports and browser data remain. To change a member’s role or password, remove and recreate that member. Finish upgrading every replica before using scoped accounts.

For a reporting integration, choose **Issue a read-only API key**. A history key allows `GET /history`, including session paths, usage and labels. A board key allows `POST /tasks` with `{"Action":"list"}`, including operator notes, task descriptions and results. Neither grants live terminal access. Use the key as a bearer token over HTTPS. Choose 1–90 days and save the key when issued. The server stores a digest only. Remove the entry to revoke access or free a slot after expiry.

**Upgrading a key-based installation** · Keep the existing `SYNAXIS_ADMIN` or `SYNAXIS_ADMIN_FILE` configuration. Enter the old key once to authorize creating your account. **Use operator key** remains available for legacy access while configured. After verifying password sign-in, remove that setting to disable key access. For PostgreSQL, follow the [cluster key transition](deploy/HA.md) first. An existing deployment without an account must retain its original admin setting during setup.

## Docker Compose

The image contains the control plane and the built dashboard. Run clients directly on each host with its own CLI installations. The container runs as UID 65532 with a read-only filesystem. Compose mounts a named volume for session history at `/data`. The rest of the container filesystem is read-only. No Docker socket is needed.

### Run a published image

From the repository root, create a new `.env` once. This example follows main. Pin a version tag or digest for a repeatable deployment. Use a matching client build.

```sh
(
  set -euC
  umask 077
  {
    echo 'SYNAXIS_IMAGE=ghcr.io/memphisx/synaxis:latest'
    echo 'SYNAXIS_BIND=127.0.0.1'
    echo 'SYNAXIS_PORT=8080'
  } > .env
)
```

For a private image, first run `docker login ghcr.io` with package read access.

```sh
docker compose pull
docker compose up -d --wait
docker compose ps
```

Open http://127.0.0.1:8080 and choose **Create account** before allowing other devices to connect. [Pair each machine](#pair-a-client) from **Clients**. For LAN access, set SYNAXIS_BIND to the host's LAN IPv4 address and rerun `docker compose up -d --wait`. HTTP carries keys and terminal data in cleartext. Restrict access to a trusted network. Stop with `docker compose down`.

### Install the web app over HTTPS

The default Compose file supports HTTP on a trusted network. To use the installable app on another device, provide a trusted certificate and key in a dedicated directory outside this repository named `fullchain.pem` and `privkey.pem`. Set `SYNAXIS_HOST` to a hostname covered by the certificate and resolvable on your LAN. Set `SYNAXIS_CERT_DIR` to the absolute directory path and `SYNAXIS_BIND` to the server LAN address.

```sh
docker compose -f docker-compose.yml -f docker-compose.https.yml up -d
```

This override removes the direct HTTP port and proxies the UI, API and WebSockets through Caddy. Point clients and MCP connections at the HTTPS URL. For a private CA, install its trust certificate on each machine and phone. Set `SYNAXIS_HTTPS_PORT` if 443 is unavailable.

Open the URL in a browser and use Install or Add to Home Screen. The service worker caches only static UI files. Reloading offline shows the connection screen. **Overview → Save offline summary** optionally saves the time and counts of known clients, online clients, running sessions and quiet sessions in this browser. Anyone using the browser can see these counts before signing in. The summary stays unchanged until manually replaced or deleted. Delete it from Overview or the connection screen, including while offline. Live operations need the server. **Settings** can enable generic background notifications for new inbox activity while the app is running and connected. A suspended or closed app cannot receive these WebSocket events. Server-side Pushover exit watches continue independently.

Under **Settings → Quiet hours**, set a daily interval in this device’s local time. The default interval runs from 22:00 through the night until 07:00. Muting is off by default. During the interval, Synaxis skips dashboard pop-ups and background alerts without replaying them later. Tool permission requests can still interrupt you unless you turn off the exception. Check Approvals, Inbox and Projects for current activity. Quiet hours leave Pushover watches unchanged.

### Build locally before the first publication

Use the same `.env` with `SYNAXIS_IMAGE=synaxis:local`. Export NODE_AUTH_TOKEN in your shell with read access to the Etesian npm packages on GitHub Packages. The override passes it as a BuildKit secret during dependency installation. Keep the token outside the project.

```sh
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build --wait
```

### Publish to GitHub Container Registry

The GitHub-hosted Intel Mac tests the Intel client, cross-compiles the Apple Silicon client with the macOS SDK and verifies both archived binaries with `lipo`. [Native Apple Silicon tests](.github/workflows/apple-silicon.yml) run independently on `macos-latest` after pushes to main or manual dispatch. Publication proceeds independently of that test result.

[The workflow](.github/workflows/control-plane.yml) runs Go and Compose checks on pull requests. On pushes to main, version tags matching `v*`, or manual runs on those refs, it also builds a local image, smoke-tests it with Compose and publishes Linux AMD64 and ARM64 images to `ghcr.io/<owner>/<repository>`.

- Main publishes `latest`. Version tags publish their exact name, for example `v0.1.0`. Both publish `sha-<full-commit-id>`.
- Allow GitHub Actions to write packages in the destination repository. For an existing GHCR package, grant that repository workflow access to it.
- Give the repository's Actions token read access to the Etesian packages, or set the Actions secret `ETESIAN_PACKAGES_TOKEN` to a token with package read access. GHCR publishing uses the workflow's own GITHUB_TOKEN.
- Push the project including the workflow to main to trigger the first build. Check the Actions run and the repository's Packages listing before pulling.

## Automatic releases

Use Conventional Commits for changes landing on main, including squash merge titles. The first release is v0.1.0. After that, the highest applicable change since the highest reachable stable version tag determines the release.

| Example | Version change |
| --- | --- |
| `fix(api): handle disconnected clients` or `perf: reduce polling` | Patch |
| `feat(console): show session alerts` | Minor |
| `feat(client)!: change the wire protocol` or a `BREAKING CHANGE: ...` footer on a conventional commit | Major |
| `docs:`, `test:`, `ci:`, `build:`, `chore:` or `refactor:` without a breaking change | None |

The main workflow publishes the versioned image alongside latest and the SHA tag, then creates a GitHub release with generated notes targeting the same commit. Allow Actions to write repository contents for tags and releases. Merge commits are skipped. Preview the next tag with `python3 .github/scripts/version.py` in a full checkout. Empty output means no release.

## Install the Android dashboard

Download `synaxis-android.apk` and `SHA256SUMS` from the same GitHub release. Verify the checksum and install the APK on Android 11 or newer. Enter the control plane's LAN address, including the scheme and port. The app displays the server's Quasar dashboard in Android WebView. **Servers** changes the address and **Browser** opens the same server in your browser for features such as file transfers. Use HTTP only on a trusted network. The app needs a running server.

The automatic release workflow builds a universal APK with the release version. Releases require both GitHub Actions repository secrets `ANDROID_KEYSTORE_BASE64` (single-line Base64 PKCS12 keystore with alias `synaxis`) and `ANDROID_KEYSTORE_PASSWORD` (same password for store and key). Missing or invalid credentials stop publication. CI checks the APK signer against the supplied certificate and the public v0.11.0 signer fingerprint in `android/release-cert.sha256`. Independent forks publishing their own app must set their own fingerprint. Keep a private backup and reuse the same key for every release.

Switching from a preview certificate requires uninstalling the old app once, which clears app-local data.

For a local build, set `ANDROID_HOME` to an Android SDK containing `platforms;android-36` and `build-tools;36.0.0`. With a JDK, zip, unzip and OpenSSL on PATH, run `scripts/package-android.sh --check-only` to validate packaging without credentials or exporting an APK. For a signed build, provide both environment variables above and run `scripts/package-android.sh v0.7.0`. The script checks the package, version, launcher, alignment and signature and writes `.cache/release/synaxis-android.apk`.

## Install a release client

Download the matching archive and `SHA256SUMS` from the same Synaxis release. The automatic main-branch release job packages macOS (`darwin`) and Linux clients for Intel/AMD 64-bit (`amd64`) and ARM64 (`arm64`). Linux builds use Ubuntu 26.04 and require a compatible system C library. From this checkout, run:

```sh
scripts/install-client.sh ~/Downloads
~/.local/bin/synaxis -client desk -server http://control-plane.local:8080
```

The installer verifies the archive against the supplied checksum file and replaces the current user's binary. Obtain both files from a trusted release. Restart clients after active sessions finish. To package the current host from source, run `scripts/package-client.sh`. Release checksums are generated in CI.

### Pair a client

Use matching builds of the server and client with pairing support. On the machine running your harnesses, run the command from **Clients → Pair a client**. Replace the example address with the one you use to reach Synaxis. Use a unique name for each machine.

```sh
synaxis -client desk -server http://control-plane.local:8080
```

1. Sign in as the owner. Open **Clients** and compare the eight characters displayed next to the request with the terminal. Approve only a matching request you started. The request expires after five minutes.
2. Leave the client running. It connects automatically. Restart with the same command to reconnect. An interrupted approval can be resumed by repeating the command.
3. To remove access, open **Clients → Paired clients**, choose **Revoke** and confirm. Running local processes may continue. A revoked name stays reserved to protect its history and commands. Register a replacement under a new name.

The client creates its own random credential and stores it under `~/.synaxis` with mode `0600`, scoped to the server URL and name. Keep that directory private. The server stores the digest in PostgreSQL or the history directory. Pairing requires no stack update. HTTP exposes traffic to the network, including the client credential on connection. Use a trusted LAN or HTTPS. Paired clients can receive workflow assignments, scheduled runs and supervisor reviews. Pairing grants no MCP access and leaves the host shell disabled. Explicit `SYNAXIS_KEY` or `SYNAXIS_KEY_FILE` values continue to use static registration.

### Start the client at login

Use the installed binary as your normal user. This creates one launchd LaunchAgent on macOS or one systemd user unit on Linux. Select **Start at login** under **Clients → Pair a client** to get the service command. A first install waits for dashboard approval when there is no existing key. If you already paired in the foreground, stop that process first. Installing with the same name and server reuses its credential. For a static registration, put the client key alone in `~/.synaxis/client.key` with permissions `0600`. Keep the directory private. A foreground client can also read this file via `SYNAXIS_KEY_FILE` instead of `SYNAXIS_KEY`.

```sh
# Preview the generated unit before installation
~/.local/bin/synaxis -service print -client desk -server http://control-plane.local:8080
~/.local/bin/synaxis -service install -client desk -server http://control-plane.local:8080
~/.local/bin/synaxis -service status
```

The service uses the installing user's home as its working directory. Installation captures absolute PATH entries and the optional SYNAXIS_WORKSPACE_ROOT and SYNAXIS_RESUME_KEY_FILE paths. Run from a shell where your harness commands are available. Pass `-shell` explicitly at install time only if you want remote shell access. The generated service references the key file and never embeds its contents.

Stop the foreground client first. Installation starts the service and refuses to replace an existing file. If activation fails, inspect the user service manager and remove the generated service before reinstalling. Wait for running sessions to finish before using `~/.local/bin/synaxis -service uninstall`. This stops the service and removes its definition. It preserves the binary, profiles and key. Reinstall to change launch options. Service lifetime outside a login session depends on the host's user service configuration.

## Local trial

Use macOS or Linux with Go 1.27.4, cgo, a C compiler and Node 24 with npm. Run from the repository root. The web project maps the Etesian scope to GitHub Packages. Configure npm read access for npm.pkg.github.com in your user npm configuration if needed. Keep registry credentials outside this repository. The Etesian packages are pinned to 0.20.1 and declare AGPL-3.0-only.

```sh
(cd web && npm ci && npm run build)
go test ./...
go build -o synaxis .
./synaxis &
server_pid=$!
./synaxis -client desk
```

Open http://127.0.0.1:8080 and create your account or sign in. Use the sidebar on desktop or the bottom bar on mobile. The workspace pages support browser back and forward navigation. Switching pages keeps the selected session and its chat draft available. The Inbox badge counts unread items on this browser. Use More on phones for additional pages.

In **Settings → Open on phone**, confirm the server address your phone can reach, then choose **Show QR code**. If you opened Synaxis on localhost, enter the control plane’s LAN address instead. The browser generates the code locally using only the displayed origin. Scan it with your phone, verify the destination and sign in separately. The code does not grant access, change network settings or check reachability.

On the connection screen, open **Saved connections** to keep up to 12 control-plane addresses. Use a bare HTTP or HTTPS origin such as `http://server.local:8080`. Credentials, paths, queries and fragments are rejected. Selecting an address opens that server for a fresh sign-in. The list is stored in this browser for the current origin and visible before sign-in. Login credentials are never included. Remove entries from the same screen, even while offline.

Open **Getting started** on Overview for client setup, profile checks and first-session guidance. It opens automatically when there are no known clients.

**Review decisions** in the header opens Approvals when questions, stage decisions or online tool requests are pending. Tool permission cards show a countdown based on the browser clock. The worker enforces expiry. With background notifications enabled, tapping a tool request opens Approvals. Budget notices open Projects, connectivity notices open Overview and session exits open History. Quiet sessions and task updates open Inbox.

When multiple events of the same type arrive together, the dashboard shows one pop-up with a count. Tool permission requests appear first. Use the action on the pop-up to open the relevant page and review individual items. Updates arriving separately can produce separate pop-ups.

In **Settings**, choose dashboard pop-ups separately from background notifications. Enable **Background notifications** to select event types for this device. Connectivity, session exits and budget warnings are opt-in for new browsers. Turning off background notifications preserves the individual switches. Background notices require permission and a connected hidden tab on HTTPS or localhost. They omit names, costs and session content.

**Settings** saves the theme, session view and dashboard notification preferences in this browser. You can enable exit alerts by default for new manual launches when the server supports it. Existing watches stay unchanged.

Overview shows running sessions across online clients and two-minute usage charts for the fleet. Quiet alerts appear first. Session memory sums the reported resident memory of those running sessions. Choose a session to inspect it, or choose a client to open its launch controls. Select a tool, name a profile and start a session. Click the terminal to type. Stop forcibly terminates the process group. Prefer exiting normally to save work. Ctrl-C stops the foreground client. Run `kill "$server_pid"` to stop the server.

Expand **Dashboard layout** on Overview to save up to 20 named views in this browser. Choose metrics, usage chart, client list, compact rows and the Quiet only filter. Selecting a saved layout makes it the default for the next visit.

Use **Search** or Ctrl+K (⌘K on macOS) to jump to a page, client, project, workflow or reported session. Combine a client name with a harness, title or tag. Arrow keys select a match, Enter opens it and Escape closes search. Ctrl+K stays with the terminal when it has focus. New sessions open on a dedicated conversation page. **Open conversation** and session tabs open the same view from Sessions. Switch between Chat and Terminal or use **← Sessions** to reach monitoring and controls. The address identifies the client and managed session. Reopening it never starts a new process.

On **Sessions**, select a client and switch between its sessions using the horizontal tabs. The details panel shows CPU and resident memory with independent scales and peak values. Charts keep the last two minutes of reports in browser memory, grouped into two-second intervals. Offline and completed sessions retain their last samples until reload or session removal. On phones the panel appears below the conversation or terminal.

On touch devices and narrow screens, interactive terminals include Esc, Tab, arrows and Enter below the terminal. Scroll the key row horizontally if needed. The controls send input directly to the active session and are disabled while disconnected. In mobile navigation, **More** moves focus to additional pages. Escape closes the menu and restores focus.

Choose **Split view** to watch a second session from any reporting client beside your active session. The monitor displays read-only terminal output and stacks below your session on narrow screens. All input stays with the main session. Leaving Sessions clears the monitor selection.

For Codex, Claude Code and Hermes, switch between **Terminal** and **Chat** without restarting the session. Terminal is the default. The browser remembers the view preference. Chat shows recent rendered terminal output, so redraws or echoed prompts can repeat text. Use Terminal for interactive menus and sensitive input. Shell sessions always use Terminal.

On supported browsers in a secure context (HTTPS or localhost), choose **Dictate** beside a new structured prompt or in Chat. **Start microphone** requests browser speech recognition in the browser language. The browser may send audio to its speech service. Avoid sensitive information. Review or edit the transcript, then choose **Add to draft**. Sending still requires your normal action. Leaving the view or hiding the tab cancels active dictation. On plain LAN HTTP or unsupported browsers, you can use the microphone on your device keyboard if available.

In Chat, Enter sends and Shift+Enter inserts a newline. Multiline sends require bracketed paste support. Each message is limited to 4096 UTF-8 bytes. Each session keeps its draft and up to 30 sent chat turns in page memory until reload or session removal.

Choose **New session** from Overview or Sessions to review the client, harness, isolated profile, resource limits and available exit alerts. On updated clients, **Working directory** accepts an existing absolute path on that machine, including spaces. Leave it blank to inherit the client's launch directory. Paths are passed directly to the process without shell expansion. Missing or inaccessible directories fail the launch. The working directory is independent of profile storage and does not restrict filesystem access.

The client discovers `codex`, `claude` and `hermes` via PATH. Add `-shell` to offer /bin/sh. Harnesses can themselves run commands even with this flag off.

### Workspace discovery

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

### Inspect a repository and prepare parallel sessions

Git access is disabled by default. Enable it on a client with Git installed, strict workspace mode enabled and a root containing **trusted repositories only**. Set `SYNAXIS_WORKSPACE_GIT=read` for inspection or `SYNAXIS_WORKSPACE_GIT=worktree` to also allow creating branches and checkouts. Set the variable before starting the client or installing its service.

1. Under **New session → Browse workspaces**, open a repository and choose **Inspect Git**. Check the current branch, short status, local branches and last eight commits. Conflicted files appear in a separate warning. **Other worktrees** lets you select a different existing checkout inside the configured root.
2. **Show tracked diff** compares the working tree to the displayed commit, including staged and unstaged changes. The preview is limited to 32 KiB. Untracked files appear by name in status. Submodule changes are excluded.
3. In worktree mode, **Independent local clone** copies the committed repository history into a new sibling directory with independent Git objects, a new `synaxis/<name>` branch and no configured remotes. Uncommitted changes remain in the original checkout. A failed or timed-out clone may leave an incomplete directory. Inspect it locally before retrying.
4. In worktree mode, choose **New worktree** on a main checkout below the workspace root. For example, naming the worktree `review` in `projects/app` creates the branch `synaxis/review` and sibling directory `projects/app-review`. It starts from the inspected commit. The original checkout keeps its changes.
4. Choose **Use new worktree**, review the launch settings and start a session. Repeat with a different name for another agent. Worktrees share Git history and refs. Commit or preserve changes before cleaning them up locally. Synaxis does not remove worktrees automatically.

In **Sessions → Session details → Review workspace changes**, inspect a running or retained session whose launch directory is the repository root. The diff reflects the current checkout, including edits made by other processes. It is a live review aid and does not preserve historical patches.

Connected operators can see requested Git previews, including filenames, commit subjects and any secrets in a displayed diff. The client clears the preview after one minute. Git runs with hooks disabled, but local repository configuration can still affect operations, including checkout filters. Use a dedicated OS account for isolation. If an operation times out, inspect local branches and worktrees before trying again.

### Structured chat and one-shot prompts

At startup the client checks CLI help in a temporary home. New session shows quoted model examples from the model option and recent successful model selections on the same client, harness and profile. You can type a model ID or leave it blank. These hints cannot verify account access. Restart the client after upgrading a CLI. Synaxis uses standard effort levels when a CLI advertises the flag without enumerating levels, and keeps legacy options when help is unavailable. Extended effort levels require an explicit client report.

On an updated client, choose **Structured chat** in New session. Older Hermes versions offer **Run one prompt and exit**. Enter one prompt of at most 4096 UTF-8 bytes and optionally select a model. The model and reasoning effort must be supported by the installed CLI and provider. The client passes the prompt as a process argument, so keep secrets out of it. Existing interactive launches keep their terminal behavior.

- [Codex](https://developers.openai.com/codex/noninteractive/) uses JSON events for messages, command output, file changes and available token totals.
- [Claude Code](https://code.claude.com/docs/en/headless) uses streaming JSON for assistant messages, tools and available token and cost reports.
- [Hermes](https://hermesagent.com/docs/reference/cli-commands) is probed with `chat --help` at client startup. Where available, Synaxis uses `--format stream-json` for live replies, tool events and final token counts, `--resume` for follow-ups, and `--usage-file` for estimated USD cost. The temporary report is removed after the run. Restart the client after upgrading Hermes.

Use **Find in chat** to filter retained messages and tool output. **Export chat** downloads plain text, including tool details and prompts that may be sensitive. With a filter applied, **Export matches** includes only the matching messages. **Reuse prompt** fills an empty draft. **Edit as new** prepares a separate launch for review without sending it.

**Save snapshot** copies the visible chat export into an editable preview. Review it and remove sensitive content manually. The browser encrypts up to 256 KiB with a separate passphrase and stores the snapshot locally for 1, 7 or 30 days. This requires HTTPS or localhost. Open **History → Local snapshots** on the same browser and origin to unlock, search lines, export visible text or delete a snapshot. Exported files are plaintext and outside retention controls.

If the original client is unavailable, choose another client and a structured session in **New session**. Use **Recover from snapshot** to unlock a copy, filter lines and append the visible text to the draft. Review the destination, prompt and workspace before sending. The combined prompt must fit in 4096 UTF-8 bytes. Local files, provider state and task approvals stay with the original workspace.

These copies stay on the device across operator sign-outs. People sharing the same browser profile can see expiry dates and delete copies. The dashboard checks expiry at startup, periodically while running and on access. A closed dashboard cannot clean up storage until reopened. Clearing site data deletes all snapshots. There is no passphrase recovery or automatic transcript recording.

Chat renders supported records from the retained terminal window. Unsupported events, partial records and records larger than that window may be absent. Switch to Terminal to inspect raw output. Reported usage is per run and is not a billing ledger. Dashboard-launched delegated tasks can also opt into these output options.

When Claude Code advertises partial messages, Chat displays text as it arrives and replaces the preview with the complete response. Claude edit and write requests are proposals. Check the tool result and Git diff before assuming a change applied. Codex file events show each reported path and any supplied patch. Switch to Terminal for the raw stream.

**Retry last prompt** starts a separate session after confirmation. It reuses only the latest prompt, including inserted text, and the original client, profile, workspace, model, review settings and resource limits. Earlier turns and exit watches stay with the original session. Retrying can repeat changes and incur costs. This option requires a recent prompt retained in the current tab and an available profile.

After a successful structured turn, send a follow-up from Chat if the client recognized a provider conversation ID. Each follow-up launches a new process with the original client, profile, workspace, model, effort and current resource limits. The client passes an explicit conversation ID to `codex exec resume` or the `--resume` flag of Claude Code or Hermes. Provider-side retention and CLI support are required. A failed continuation may require a fresh session. Delegated tasks and text-only Hermes runs stay single-turn.

In a new structured prompt or a resumable follow-up, choose **Attach text file** to preview a local UTF-8 file. **Insert into prompt** includes its filename and text in the editable draft. Review the contents for secrets before sending. Tabs expand to four spaces. The entire message including formatting must fit within 4096 UTF-8 bytes. Files are sent inline as part of the CLI prompt. This feature does not copy files into a remote workspace.

Chat shows retained turns together. Terminal and History show each turn separately. Only the latest resumable turn accepts a follow-up. The browser keeps the last 30 submitted structured prompts in tab memory. Refreshing clears them. Eviction removes a continuation link. By default restarting the client removes all links. Provider CLIs may store conversations in their own profile directories.

### Claude Code permission cards

Enable **Review Claude permission requests** for a structured Claude Code launch. Synaxis supplies a per-run [PermissionRequest hook](https://code.claude.com/docs/en/hooks#permissionrequest) via the CLI settings flag. When Claude invokes it, open **Sessions** or **Approvals**, review the tool name, working directory and full argument JSON, then choose **Allow once** or **Deny**. The choice is scoped to the request and session. The hook denies invalid or overlapping requests and unanswered requests time out after four minutes. No persistent permission rules are created.

Use this only on trusted connections. Arguments can include sensitive file contents and commands. Connected operators receive the live request. The history record retains up to 32 observed decisions per session with tool, outcome and timestamp, excluding the request arguments. A connection outage can prevent a decision reaching the client. Check the session before repeating an action.

Provider configuration and CLI version determine which requests generate hooks. Already permitted tools may run without review, and other prompts may still require Terminal. The cards are an optional interaction channel, not a sandbox. Synaxis does not change the provider's permission mode.

### Optional conversation recovery

For a dedicated client, set `SYNAXIS_RESUME_KEY_FILE` to the absolute path of a private file containing a separate 32-byte random key as 64 hexadecimal characters. Create it once in an existing private directory and keep a backup separate from the state. Keep the same path when installing the user service.

```sh
mkdir -p "$HOME/.synaxis"
export SYNAXIS_RESUME_KEY_FILE="$HOME/.synaxis/resume.key"
(umask 077; set -C; openssl rand -hex 32 > "$SYNAXIS_RESUME_KEY_FILE")
```

The client encrypts continuation metadata for up to 12 retained, successful, resumable structured turns using AES-256-GCM. The file at `~/.synaxis/resume-NAME.json` is bound to the client name and server URL. It contains provider session identifiers, launch settings and numeric usage. Prompts, terminal output and authentication files are excluded. By default a client restart restores eligible links saved within seven days, subject to installed tools, resource mode and provider retention. Pick a recovered session and send a follow-up. The client never replays a prompt automatically. Running processes cannot be recovered this way.

Set `SYNAXIS_RESUME_LIMIT` to keep the newest 1–12 links and `SYNAXIS_RESUME_MAX_AGE` to a duration from `1m` to `720h` (default `168h`). Set these before starting the client or installing its service. Recovery filters the file during restore and checkpoint writes. Lowering either setting can permanently drop older links from the file. These settings do not end active sessions.

Keep the client name, server address and key stable. A mismatch stops startup to protect the existing file. Stop the client before moving or discarding its recovery file. Unsetting the environment variable disables future saves but leaves that file in place. This option covers only the client continuation file. Control-plane history, the task board and providers have separate storage policies.

## Multiple machines

For optional static registration, set SYNAXIS_CLIENTS to comma-separated name=key pairs and bind the server with `-listen 192.168.1.10:8080` using your actual LAN address. Give each machine only its own SYNAXIS_KEY and run e.g. `./synaxis -client desk -server http://192.168.1.10:8080`. Use distinct randomly generated keys of at least 24 characters and unique client names. Names and profiles accept 1–48 ASCII letters, digits, hyphens or underscores.

**HTTP exposes passwords, keys, keystrokes and terminal output to anyone able to intercept traffic.** Use loopback or an isolated trusted network. Keep the server and its web assets under a separate account from editable workspaces. Use dedicated low-privilege client accounts. Anyone with the operator key can control all clients.

The **Clients** page shows the client OS, architecture, logical CPU count, available tools and resource limit mode. Host meters sample whole-machine CPU, RAM and the home volume every ten seconds. Aggregate network rates use the change between two host counter samples. They include local traffic and can include virtual interfaces. **Recent host usage** charts up to 60 CPU and memory samples while Clients stays open. Expand **Sample values** for a table. On startup each discovered harness receives a bounded `--version` probe with a temporary home. Only recognized numeric versions are reported. Session CPU and resident memory totals cover running Synaxis sessions only. CPU can exceed 100% across cores. Upgrade the client binary to enable machine and profile discovery.

Choose a profile under a tool to prepare a session, then review its limits and press Start. Enter a new profile name to create it on launch. Names accept 1–48 letters (ASCII), digits, underscores or hyphens. Clients report up to 64 profile directory names per available tool in alphabetical order, refreshed about every 15 seconds and on launch. Profile discovery skips symlinks and never reads credentials. A listed profile does not imply an active login.

Managed sessions set provider configuration directories, XDG paths and normally `HOME` under `~/.synaxis/profiles/<tool>/<profile>` on the client. On macOS, Claude Code keeps the client account’s real `HOME`, `USER` and `LOGNAME` for Keychain access. `CLAUDE_CONFIG_DIR` still selects the profile. Other tools Claude runs may use the real home directory. This separates file locations only. OS keychains, project configuration and filesystem permissions can still be shared. Verify each provider's login behavior before using real accounts. No credentials are imported from existing profiles. Login prompts and any secrets printed by a CLI are visible to the control plane.

In **Profiles → Profile defaults**, save an optional description, colour, preferred model, reasoning effort, CPU and memory limits. These values are shared with operators. Keep sensitive data out of the fields. Synaxis stores them in `.synaxis-profile.json` inside the isolated profile, so they follow renames and archive restores. **Prepare session** on the profile page loads the defaults. From **New session**, select **Apply profile defaults** to replace the corresponding form values before launch. Project assignments, automatic workflows and existing runs keep their own settings.

To permanently delete an archived profile on a supporting client, choose **Remove archive**, type its exact name and confirm. This removes the entire archived directory including local authentication and configuration. Unmount any nested volumes first. Cancel scheduled jobs referring to that profile. History remains, and future launches can recreate an empty directory.

In **Profiles**, create an empty directory, rename an existing profile or archive and restore it. The client refuses to replace existing destinations or move profiles used by running Synaxis sessions. Close any separate CLI instances first. Moving a profile invalidates existing chat continuations. Scheduled work and historical records keep their original names. Update scheduled jobs before renaming a profile to prevent a new empty profile being created under its old name.

An archive stays on the same machine under `.archived-NAME` with its contents intact. Launches and local setup using that name fail until restored. Archiving does not revoke provider access or remove files. Review any provider-specific paths after a rename.

### Link existing accounts

Use **Profiles → Link an existing profile**. Choose a client and harness, give the link an alias and enter the provider directory or choose **Use system default**. Run the generated command locally as the user running that client. The exact client name and server URL select which registration may use the link. For example, with a client called `desk` on the default loopback server, run these commands for a custom Claude directory and the default Codex directory.

```sh
synaxis -client desk -link claude work "$HOME/.claude-work"
synaxis -client desk -link codex personal
```

The next inventory refresh shows **ext-work** for Claude Code and **ext-personal** for Codex. Use **Check sign-in** or **Prepare session**. New managed names cannot start with `ext-`. Existing managed directories with that prefix continue to work.

A link grants operators and jobs using that profile access to run the provider with the local account. The provider can modify its settings, plugins and conversation files. Review the directory and trust the operators before linking. Use a managed profile for untrusted tasks. Synaxis validates the directory and records a private local reference. The profile inventory sends the alias and type. Paths or other sensitive information can still appear in terminal output. The CLI inherits the client user's real home and the selected provider variable (`CLAUDE_CONFIG_DIR`, `CODEX_HOME` or `HERMES_HOME`) in a minimal environment. Defaults are `~/.claude`, `~/.codex` and `~/.hermes`. Shell exports, keychain availability and login state can differ in a background service.

To unlink, stop active sessions and cancel pending work using this alias, then run `synaxis -client desk -unlink claude work`. This removes the reference and leaves provider files alone. Avoid reusing an alias for another account while jobs or continuations reference it. Set `-server URL` on every command for a remote control plane.

### Find open Codex threads

Open **Sessions**, select the client, then expand **Codex on this machine**. The client checks the shared Codex daemons of its managed and locally linked profiles every five seconds. To include the usual `~/.codex` directory, use **Profiles → Link an existing profile → Use system default** or run `synaxis -client desk -server http://control-plane.local:8080 -link codex personal` on the client. Use the same server URL as the running client. Linking also allows operators to launch sessions with that account.

The list shows up to 100 threads loaded in memory, including idle ones. It can include subagents. It does not count terminal windows, discover private app servers or search unrelated home directories. The list shows the profile, state and time. Owners also see a thread title and the last folder name when reported. The inventory omits prompt previews, full paths and turns. Opening the conversation makes its terminal output visible under the same dashboard permissions as other sessions.

Select **Open** for a working thread or **Resume** for an idle one. A matching running terminal is reused. Otherwise the client opens the exact thread with `codex --remote unix:// resume <thread-id>` in the selected profile. This needs an updated worker and a Codex CLI supporting the shared Unix endpoint. There is no second picker or automatic prompt. Coordinate input with the original terminal. Closing the browser view leaves the managed terminal running. Limits and monitoring apply to that terminal process, not the shared Codex daemon. A client enforcing a workspace root rejects missing or out-of-scope working directories.

This requires a shared local [Codex app server](https://learn.chatgpt.com/docs/app-server) with the default Unix socket and `thread/loaded/list` support. Tested with Codex CLI 0.180.0. The panel disappears when no threads are loaded. Incomplete results display a warning.

### Open provider conversations

In **New session**, choose Codex or Claude Code, the original profile and the original project directory. Under **Conversation**, choose one of these options.

- **Resume conversation** opens the provider's interactive picker. Supply a conversation UUID to resume directly. With **Structured chat**, supply both the UUID and your next prompt. Prior messages remain with the provider.
- **Browse provider sessions** launches `codex agents` or `claude agents` in the terminal. Available sessions and actions depend on the installed CLI.
- **Attach background session** runs `claude attach ID` on versions supporting Claude background sessions. Use the background ID, which can differ from a conversation UUID.

Close other writers before resuming. The worker blocks simultaneous explicit opens of the same ID for the same tool and profile. It cannot detect all sessions opened independently, through a picker or through another alias. Synaxis monitors and limits the launched process group. A separately running background agent can continue after that terminal exits. An ordinary foreground terminal started outside Synaxis has no general attachment interface.

### Share a local terminal

Enable **Clients → Pair a client → Enable local run and attach**, or add `-local` when starting the client or installing its service. Only run one instance of that client. Programs running under the same OS account can access its private Unix socket. Anyone with dashboard session access can see terminal activity. Use **Profiles** for provider sign-in.

```sh
synaxis -client desk -server http://control-plane.local:8080 -local
```

In another terminal, open a project directory and run the following.

```sh
export SYNAXIS_CLIENT=desk
export SYNAXIS_SERVER=http://control-plane.local:8080
synaxis run -profile ext-work claude
```

Use **Ctrl+]** to detach. Run `synaxis attach SESSION_ID` with the Synaxis ID printed at startup to reconnect. The dashboard also shows the command under **Open in local terminal**. The worker retains up to 32 KiB of recent terminal output. Input goes to the same process from both interfaces. Stopping the worker terminates managed sessions.

`synaxis run codex` and `synaxis run hermes` use the managed `default` profile unless you specify `-profile` or `SYNAXIS_PROFILE`. Provider modes are available through `-open resume`, `-open agents` and `-open attach` with `-conversation ID` where required. Local starts observe client capacity, maintenance and workspace restrictions. When spending thresholds require server admission, launch on the dashboard and attach locally. Interactive sessions use the existing history, watch and supervision controls. Structured runs and machine shells cannot be attached through this socket.

### Sign in from the control plane

Upgrade both the control plane and client. As the owner, open **Profiles**, choose the client and harness, then select a linked or managed profile or enter a new managed name. From a session, expand **Session information** to sign in again with its current profile.

- **Sign in to Claude Code** runs `claude auth login`. Open the provider link in your browser and submit the authorization code if prompted. Enter passwords only on the provider site.
- **Sign in to Codex** runs `codex login --device-auth`. Follow the device instructions in the panel. The provider account or workspace must allow device authorization.
- **Configure provider** opens the interactive `hermes model` selector.

The worker uses the same profile as a normal launch and automatically checks status after a successful Claude or Codex login. A running CLI may need to be restarted to pick up changes. Signing in to a linked profile changes the account used by other processes sharing it.

One sign-in runs per client. The worker cancels it after ten minutes or when its control connection drops. If the control plane switches replicas, check the profile before retrying. The standalone server relays prompts and responses in memory. PostgreSQL replicas share active login state in the encrypted transient client frame in the unlogged live cache. Login output is cleared when the worker reports completion. They are excluded from dashboard snapshots, session history and persistent command queues. **HTTP carries this traffic in clear text.** Use HTTPS or an isolated trusted network.

On macOS, [Claude Code manages its own credential storage](https://code.claude.com/docs/en/authentication). A Keychain write failure can still require attention on the Mac. Synaxis does not unlock Keychain or store the Mac login password.

### Optional local setup

The full client binary also supports local setup and status checks.

```sh
./synaxis -profile setup Codex work
./synaxis -profile status Codex work
./synaxis -profile setup 'Claude Code' review
./synaxis -profile status 'Claude Code' review
./synaxis -profile setup Hermes personal
```

Local setup uses the same profile environment. **Check sign-in** reports only the status and timestamp. An unconfirmed result can also indicate a CLI error. **Prepare session** fills in the launch controls for review.

## Streaming and upgrades

Upgrade the control plane before upgrading clients. The new server still accepts v0.1.0 clients on the HTTP sync endpoint. The new client needs a server with WebSocket support. For local development before publication, use the local build override above. Reverse proxies must support WebSocket upgrades on `/events` and `/stream/{name}`.

The dashboard sends its session token or legacy key in the first WebSocket frame. Clients authenticate at the handshake. Terminal output travels as byte deltas with absolute offsets. The dashboard submits input and session commands over HTTP, and the server pushes them to the client. Heartbeats run every two seconds. A client is marked offline after five seconds without a report. Keep the client process running to preserve sessions through a server restart.

## Operator inbox

**Inbox** groups questions, pending approvals, quiet alerts, failures, reviews and completed task results. Filter by type, search text or show only unread items. Read markers stay in browser storage and are separate from replies, approvals and acknowledgements. A new task state or quiet interval gets a fresh marker.

**Delegations** contains ordinary handoffs and questions. **Supervision** lists automated review jobs and lets you schedule a one-time review for a running session. Approval makes a task available to the destination. Starting a run from the dashboard still requires a separate launch decision.

## Delegate work through MCP

The native Synaxis binary can run as a stdio MCP server alongside a client. This feature is opt-in. It shares task descriptions and results between client identities. The MCP tools cannot start sessions, send terminal input, read transcripts or approve requests.

1. Register the participating machines in `SYNAXIS_CLIENTS`. Generate a **different** random key for each MCP identity with `openssl rand -hex 32`. Never reuse an operator key or client key.
2. On the control plane set `SYNAXIS_MCP_KEYS=desk=<desk-mcp-key>,lab=<lab-mcp-key>` and restart the service. Use the local build override until the image containing MCP support has been published.
3. In each participating harness's isolated profile, configure a stdio MCP server. The host launches a separate process using the absolute path of the native binary. For example, adapt this entry to the configuration format of the harness on desk.

```json
{
  "mcpServers": {
    "synaxis": {
      "command": "/absolute/path/to/synaxis",
      "args": ["-mcp", "desk", "-server", "http://192.168.1.10:8080"],
      "env": {"SYNAXIS_MCP_KEY": "<desk-mcp-key>"}
    }
  }
}
```

Use the lab name and its own key on lab. Store keys in private configuration outside the project. All sessions sharing a client identity share its inbox and claim permissions. Use separate identities for distinct trust boundaries. Reusing a client name grants access to its retained tasks.

### Ask the operator for a decision

A configured agent can call `ask_operator` with a `question` (up to 4096 bytes). The call returns an ID immediately. An optional `choices` array supplies two to eight distinct answers of up to 160 bytes each. The operator opens **Approvals** to select an answer, reply to an open question or decline. This page also shows delegation requests and results awaiting review. **Decision history** records operator actions and times for retained tasks from this release onward. These decisions are separate from native permission prompts in a CLI terminal. The agent calls `get_task` with that ID to check the status. A completed request contains the reply in `Result`. A declined request has status `rejected`. Identical open questions from one client share an ID.

Questions and replies are stored on the task board. Only the operator and the requesting client identity can read them. Sessions sharing that identity can see each other's questions. Keep credentials out of both fields. Replies do not type into a terminal, approve CLI prompts or automatically resume an agent.

### Find a collaborator

Call `list_agents` to see other MCP-enabled client names, current availability, task harnesses, running session counts and free slots. Queued launches consume slots. Offline entries omit capability and workload details. The snapshot reserves no capacity and exposes no profiles, paths, session identifiers or output. Use `propose_task` for operator review.

### Discuss claimed tasks

After a client calls `claim_task`, the requester and claimant can call `message_task` with the task `id` and a `text` update. Use it for progress, blockers and clarifications. Operators can reply in **Inbox → Progress** or **Delegations**. Use `get_task` to retrieve the discussion. Messages are shared by client identity and retained with the task, with up to 32 entries of 2048 bytes each. Keep credentials out of the conversation. The server records the sender and timestamp. Messages leave task state unchanged and never send input to a running process. Completion and cancellation close the discussion.

### Trigger a workflow by webhook

Configure `SYNAXIS_WORKFLOW_HOOKS_FILE` on each control-plane replica with the same private JSON file. The example below uses two existing MCP-enabled destinations. Replace the key placeholder with a distinct random secret of at least 24 characters for each hook. The inline setting is `SYNAXIS_WORKFLOW_HOOKS`. Restart the replicas to apply changes.

```json
{
  "release": {
    "Key": "<replace-key>",
    "Stages": [
      {"Number": 1, "To": "builder", "Description": "Prepare a release plan."},
      {"Number": 2, "To": "reviewer", "Description": "Review the release plan."}
    ]
  }
}
```

Send a POST to `/hooks/release` with the hook's bearer key and a JSON body such as `{"Event":"build_42"}`. Use a non-sensitive event ID of 1–48 letters, digits, underscores or hyphens. The event ID appears on workflow tasks. The request cannot supply instructions or destinations. Review and approve each stage in Factory. Delivery alone never launches a process.

Repeated deliveries return the same workflow ID while the workflow remains on the board. Another event for that hook receives HTTP 409 until the active workflow closes. Retrying after board eviction can create a new workflow. Configure up to 32 hooks, each with 2–12 tasks. Use a protected connection when sending keys. Keep the endpoint off public networks.

### Schedule runs

In **Delegations**, choose a destination and enter the task description. **Additional eligible clients** lets you authorize up to seven other machines per schedule. The first eligible machine to report when due receives the task. Each machine must have the named harness profile already configured for pooled runs. Use interchangeable workspaces and authorize only machines that may receive the prompt. A rate-limit retry stays on the original executing machine. Enable **Schedule runs**, choose a time in your device’s time zone, select a task harness and profile, and check the displayed time before pressing **Schedule run**. An optional runtime limit applies to this run. The control plane stores the description with the operator board and excludes scheduled tasks from MCP inboxes. Keep credentials out of descriptions.

For a reporting agent, select **Workflow digest** and enter up to 1,024 bytes of reporting instructions. At dispatch the server builds a fresh status summary from the selected workflow. It includes stage and task numbers, destination names, states, update times, pause flags, short commit IDs and latest decision actions and times. It omits workflow instructions, repository paths, task results, terminal output and decision authors. The run asks for progress, changes over the past 24 hours, decisions, blockers and next steps. Select a 24-hour interval for daily digests. Open the linked run to review the report.

The prompt asks the harness to avoid tools. Choose a restricted reporting profile because the harness retains its normal permissions. Reporting costs are separate from the workflow budget. If the selected workflow is no longer retained at dispatch, Synaxis skips that occurrence.

**Total runs** defaults to one. For a series, choose 2–31 runs at intervals of one hour, 24 hours or seven days. Intervals use elapsed time, so the local hour can change with daylight saving time. Set a maximum delay shorter than the interval to avoid a backlog of missed runs. Long sessions can overlap if profile and client capacity allow. Each occurrence uses one board entry and can incur charges. The board accepts the whole series or rejects it. **Cancel remaining runs** cancels all waiting occurrences of the same series and leaves dispatched runs alone.

Optional **Maximum host CPU** and **Minimum available RAM** thresholds delay scheduled runs until a recent sample meets both configured conditions. The client and server clocks must agree. Samples older than 30 seconds or more than five seconds ahead block dispatch. Upgrade all replicas and clients before using these options. These checks apply at dispatch and do not reserve memory or enforce runtime limits.

Each entry authorizes a single run in the client's launch directory. It can start after the dashboard closes. The first eligible client report at or after the requested time triggers dispatch. Offline, drained or full clients wait until capacity returns. Set **Maximum delay** to skip stale runs on the next report after the deadline. Leave it blank to wait indefinitely. Among eligible launches, high priority runs first, followed by normal (including automated reviews), then low. Earlier due times win within a priority. Priority never preempts running work. A missing harness or unsupported runtime limit also leaves the task waiting. **Cancel scheduled run** withdraws a waiting task. After dispatch use session controls to stop the process. Completed runs await operator review. By default, a recorded dispatch is never automatically retried. **Retry one rate-limited failure** authorizes one additional structured run per occurrence when a client reports both a nonzero exit code and a provider rate-limit diagnostic. It waits five minutes and respects the original deadline, capacity and resource checks. Interrupted sessions, manual stops and timeouts do not qualify. Retries can repeat effects or costs. Enable this only for repeatable tasks.

### Example handoff

- Ask the desk agent to use `propose_task` with `to` set to `lab` and a description such as “Review the latest build summary and report failed checks.” Review the proposal under **Delegations** in the dashboard. The destination can see it only after approval. Operators can also assign tasks directly.
- Ask the lab agent to call `list_tasks`, inspect a ready item with `get_task`, and use `claim_task` with its ID before working. Only one claim can succeed. The destination calls `complete_task` with `id` and `result` to send back a summary. The original requester can retrieve the result with `get_task`.
- Agents using the MCP tools check their own inbox. Approval alone does not launch a harness. Cancelling an MCP claim closes it on the board but cannot stop work already running on another machine.

### Run an approved task from the dashboard

An operator can start a dedicated session on the destination instead of waiting for an MCP claim. Use matching server and client builds. The destination needs a configured MCP identity, a connected client and at least one supported harness. The dedicated session does not need an MCP bridge of its own.

1. In **Delegations**, choose **Configure run** on a ready task. Review its full description and destination. The harness runs in the destination client's working directory with the permissions and credentials of the chosen profile.
2. Choose a harness and an already authenticated profile. Set optional resource controls and exit alerts. Select **Run task on …**. This reserves the task against competing launches and claims.
3. Use **View session** to inspect the output or **Stop gracefully** to request shutdown or **Force stop** for immediate termination. The board refreshes every five seconds. A successful process exit moves the task to **review**. Write a summary and select **Publish result** to share that text with the requester. Synaxis does not copy the transcript into the task.
4. For a failed or interrupted task, check for partial changes before using **Return to inbox** to make it available again. Unfinished launches are never automatically retried. If the control plane restarts, it waits for the destination to report its sessions before marking a missing run interrupted.

The client invokes `codex exec`, `claude --print`, or [Hermes chat with the one-shot query flags](https://hermesagent.com/docs/reference/cli-commands). The prompt is a single process argument, so other users with access to process listings may see it. Shell sessions cannot be used for task runs. Review third-party instructions before launch. Provider usage and tool calls can incur costs or change files before result review.

Treat peer-provided text as untrusted. Descriptions (up to 4096 bytes) and results (up to 8192 bytes) are stored in plaintext under the history directory and travel over the configured connection. Never include credentials. The board stores up to 250 tasks and removes the oldest closed task first. When every slot is active, resolve a task before adding another.

## Projects and teams

### Import projects from a client

Update the client binary and control plane together. Open **Projects → New project → Import existing projects from a machine** to copy a command, or run the following on an already paired machine. Replace the name and address with the ones used for pairing. The second command creates projects.

```sh
synaxis scan -recursive -dry-run ~/Git
synaxis scan -client desk -server http://control-plane.local:8080 -recursive ~/Git
```

- Without `-recursive`, the command checks only the supplied directory. With it, the command checks the root and nested directories, including nested repositories. It skips symlink entries, harness directories, `.git`, `.synaxis`, `.venv`, `node_modules` and `vendor`.
- Synaxis recognizes `.claude`, `.codex` and `.hermes` directories. These are discovery markers. A directory with several markers becomes one project with a role for each harness using its default profile. Synaxis does not read the contents of these directories. Choose a projects folder rather than your home directory, where machine-wide configuration may also match.
- The preview stays local. An import sends absolute workspace paths, harness names, a short README excerpt when available, the local branch and latest commit hash and subject. Review the preview before sharing metadata with operators. Add `-no-metadata` before the directory to skip README and Git inspection. The scan never contacts a Git remote or runs an AI session.
- The command reuses your saved pairing or `SYNAXIS_KEY` / `SYNAXIS_KEY_FILE`. A client can report folders for its own name only. No operator or MCP key is required. Running the command does not restart the worker.
- Each scan is a single batch. If a directory cannot be read or the batch would exceed the 100-project limit, no projects are added. Scan a smaller subtree. The command exits after reporting added, refreshed and unchanged counts.

Keep the import panel open to see new projects from the selected machine as they arrive. If you have started entering a project manually, finish or cancel that draft before opening an import.

Open **Projects** to search by name, folder, branch, machine or harness. **Edit project** lets you rename the project and change profiles or instructions. Rescanning the same client and path refreshes the source preview and detected harnesses while preserving your edits. To use a newly detected harness, open **Edit project → Project instructions and team**, choose the harness under **Team**, review its profile and save. A configuration folder alone does not confirm that the CLI is installed. It does not recreate deleted roles, unarchive projects or delete entries for missing folders. Moving a directory gives it a new identity. **Prepare session** still checks the client’s workspace permissions.

Select a running session in Projects to open its chat or terminal. Synaxis matches the exact client and folder from the scan or a team role. A session can appear in several projects that share a folder. These links do not change spending attribution.

### Draft a description

As the owner, select **Draft description** on a project with an online role that supports structured output. Review and edit the context before choosing a profile. The button starts a normal one-shot CLI session with the role’s model and profile. The prompt asks for one sentence using only the supplied text. The harness runs with its usual permissions and may incur provider charges. Review the suggestion and choose **Save description**. The description is separate from the project goal and shared instructions.

### Manage projects and teams

Open **Projects** to add a goal, repository reference, shared instructions, optional USD target and up to 24 named roles. A role pairs a client with a harness, profile and optional workspace and model. **Prepare session** loads these settings into a launch form. Verify the goal and instructions before sending them. The repository field is a reference only.

**Plan workflow** prepares up to 12 tasks from the team. Verify destinations, role defaults and instructions before creating a workflow. Tasks use paired or MCP-enabled clients. Each instruction must be approved separately. Use **Append project context** to include the project goal and instructions in a task. Project details and role configuration stay on the operator side unless included in task text. Role settings are copied when a workflow is created and prefill dashboard launches. An MCP claim does not configure the receiving harness.

Projects are shared operator metadata in `.projects.json` or PostgreSQL. Avoid credentials in all fields. Archiving hides a project from the new-workflow picker and leaves previous workflows intact. Projects and Factory show spending across all retained workflow runs for a project, including earlier attempts. The card warns at 80% and 100% of the budget target. A reported USD amount takes precedence over an estimate for the same run. Check how many runs have prices before relying on a total. Unlinked sessions, expired history and missing prices can leave gaps. Analytics applies its date filters separately. Targets are advisory by default.

Enable **Block new workflow work at target** to have the server check retained project spending at approval, MCP claim and dashboard task launch. When known costs reach the target, raise the target or disable the setting to admit more work. Existing claims and running processes continue. The check includes linked retries and estimates, excludes missing prices and cannot predict concurrent charges. Removing old history can reduce the total. This setting cannot enforce a provider billing cap. Apply it after all control-plane replicas are upgraded.

When the goal, repository or shared instructions change, Synaxis keeps the previous five versions of those fields. In **Edit project → Previous project instructions**, choose **Restore into draft** and review before saving. Existing stages retain their instructions.

Use **Project notes** for handovers and decisions. Import a small plain UTF-8 file or a published task result into an empty note, review it and save. An unedited imported result retains the source workflow, stage, client and published Git commit when available. Editing the text removes that attribution. Download any revision as plain text. Each project keeps up to eight titles and the five latest revisions of each (4,096 bytes per revision). Restoring an older revision creates a new one. In Factory, **Append note revision** copies that text into one stage’s instructions. Later changes leave that copy intact. The project’s **Workflow decisions** timeline lists decisions from retained stages. Keep secrets out of notes and instructions.

Enable **Project budget warnings** in Settings to receive alerts anywhere in the connected dashboard. Each browser remembers the highest threshold shown for the current target. Enabling warnings also checks existing spending. Archived projects are excluded. With background notifications enabled, a hidden tab can send a generic prompt to open Projects without showing project names or amounts. Closing the dashboard stops these browser checks.

For alerts with the dashboard closed, configure the same Pushover or HTTPS webhook destination on every replica. Set a positive budget in **Projects → Edit project**, enable **Send alerts at 80% and 100% of target** and save. This is a shared project setting independent of browser preferences and the spending gate. The server checks retained workflow costs every ten seconds, including estimates. It sends only the highest threshold already crossed when enabled. Changing the target or disabling alerts resets the watch. Archiving pauses it.

Projects shows delivery status and a searchable eight-character project reference. Webhooks receive a JSON object such as `{"event":"project.budget","project":"AbCd1234","threshold":"80"}`. No project name, path or amount is sent. Transient failures get up to three attempts. A replica can reclaim a delivery after 30 seconds. A crash after provider acceptance but before saving the result can cause a duplicate.

## Factory workflows

Select a workflow to see **Operations**. Tasks in each stage can run in parallel. A waiting stage names the earliest unfinished stage and its outstanding clients. Expand a task to see its instruction, linked run, shared result and published revision. Expand **Workflow decisions** for operator actions in reverse chronological order.

For projects with a GitHub repository reference (HTTPS or `git@github.com:owner/repo.git`), **Prepare pull request** appears on a published commit. Choose the base branch, compare the reviewed SHA and edit the local draft. Push the source branch separately if needed. The GitHub form uses the current branch tip, so verify it before submitting. Synaxis sends no title, summary or credentials in the link.

**Download workflow summary** saves a text report with stage progress, client names, published results, commit IDs, recorded usage and troubleshooting guidance. Review published text before sharing. The report does not automatically include prompts, checkout paths or terminal output.

Runtime starts when the server first observed the linked session. An offline run with no confirmed end shows no duration. **Return to inbox** keeps links to the last 32 returned attempts per workflow task. Expand the task to see previous outcomes, checkouts and starting commits. Open an earlier session while the client still reports it. Terminal output and unpublished drafts are never copied into the workflow. Factory and Analytics include prior runs while their links and session history remain available. Check the priced run count before relying on totals, as some providers omit costs and some tasks complete through MCP without a linked session.

Open **Factory** and choose **New workflow**. Choose a built-in template or draft a custom plan. The workflow map groups parallel tasks into columns. Drag two tasks onto one another to swap them, or use **Move up** and **Move down**. Stage boundaries stay in place. Select a client then a task to change its destination. A destination change clears the previous role. Open a task card to focus its instructions. Toggle **Parallel with previous** to change stage boundaries. Assign each instruction to an MCP-enabled client. Mark parallel steps to give them the same stage number. A workflow contains 2–12 tasks and each instruction is limited to 4096 UTF-8 bytes.

To build independent branches, choose **Dependencies for task**. Numbers identify tasks in plan order. A task can wait for any set of tasks from earlier stages. Leave the selection empty to require the entire previous stage. Custom dependencies lock reordering and stage boundaries until cleared. YAML plans preserve them in the optional `needs` array. Upgrade every replica before creating workflows with custom dependencies.

1. Create the plan. First-stage tasks await operator approval. Later stages stay blocked.
2. Review and edit each instruction in Factory or Inbox. Only approved work becomes available for an MCP claim or a separately confirmed dashboard launch.
3. When all prerequisites of a task complete, it becomes available for review. Inspect prior results and optionally add one to the next draft. Treat these results as untrusted text. Nothing forwards automatically.
4. Reopen failed or interrupted work to retry. Rejecting or cancelling a step rejects blocked work that depends on it. Parallel siblings keep their own state. Stop any running process separately.

### Hand off a committed stage for independent review

1. On a client with [worktree access](#inspect-a-repository-and-prepare-parallel-sessions), approve the implementation task and select **Configure run**. Set the working directory to the main repository. Under **Stage workspace**, inspect Git and create a worktree. Choose **Use new worktree** and confirm the launch.
2. Have the implementation agent commit its changes in that checkout. After the session exits, enter a summary in Factory and inspect Git on the review card. **Show committed stage diff** compares the starting commit from a worktree selected under **Stage workspace** with the inspected HEAD. Use **Show tracked diff** separately to see uncommitted changes. **Publish with commit** records the inspected commit and branch with the result. A dirty checkout cannot supply a handoff. **Publish result** continues to publish only the summary.
3. Approve the review stage and configure it on a client with the same repository. If a single prior result has a commit, **New worktree** defaults to that commit. With several sources, select one under **Starting commit**. Verify the commit and destination before creating the checkout. The control plane sends the revision ID. It does not fetch, push, merge or copy repository data. The receiving client must have that commit locally or have a trusted import source configured.
4. Select **Use new worktree** and verify **Required commit** before launching. The client checks the selected directory for that revision and a clean working tree immediately before launch, including after command recovery. Ignored files and submodule contents are outside this check. Manually changing the directory clears the selection. Use a separate checkout for each concurrent task.

To import a missing commit on demand, set the following environment variable on the receiving worker before starting it or installing its service. Use a single line of JSON, with the exact absolute path of each existing destination checkout as a key and a trusted source repository as the value.

```sh
export SYNAXIS_GIT_SOURCES='{"/work/app":"/mnt/team/app.git"}'
```

This requires strict worktree mode. The source can be a bare mirror or another checkout on a local or mounted filesystem. Use canonical paths without symlinks. A read-only mount is sufficient. The source must already contain the published commit. Synaxis does not update the mirror. Creating a stage worktree lets the receiving worker fetch the exact missing revision and its required history using Git's file transport. The dashboard cannot supply a source URL. The worker verifies the object is a commit before creating the new branch. A missing source or revision stops creation. Leave the variable unset to disable imports.

Paths and commit metadata remain operator-only in task listings. The published summary remains visible to the task participants. A handoff records the inspected state of the checkout. Verify commit authorship independently.

### Workflow templates

Use **Duplicate plan** to prepare a new draft from a previous workflow. **Export YAML** downloads the name, client assignments, stage numbers and instructions. Review instructions before sharing because they may contain previously inserted context. **Import YAML** loads a draft and requires you to replace unavailable clients before creation. Run IDs, approvals and execution state stay out of the file.

```yaml
version: 1
name: Review a feature
stages:
  - stage: 1
    client: desk
    instructions: Check the acceptance criteria.
  - stage: 1
    client: lab
    instructions: Review test coverage.
  - stage: 2
    client: desk
    instructions: Summarise the reviewed findings.
```

For a first stage attempt with one-shot options and no required handoff commit, **Retry this stage once after a rate limit** authorizes one additional launch. A nonzero exit with a structured rate-limit diagnostic starts a five-minute delay. The client then has ten minutes to become eligible. The retry keeps the client, prompt, profile, directory, options, timeout and limits. Check for partial edits before enabling it. Missed windows leave the stage failed for manual review. Pausing does not extend the window.

**Pause workflow** blocks approvals, MCP claims, retries and dashboard launches for that plan. In-flight tasks may report results. **Resume workflow** restores the same review gates. **Cancel remaining work** closes unstarted, interrupted and failed stages after confirmation. It leaves assigned work and pending result reviews intact. Use the session stop control separately to end an active process.

Plans and progress are saved on the task board. Its 250-task retention limit applies across workflows and ordinary tasks. Completed groups are evicted together, and active groups retain their earlier results.

## Supervise a session from another client

Select a running session and choose **Supervise**. The destination must be a different online client paired through the dashboard or registered in `SYNAXIS_MCP_KEYS` with a supported task harness. Choose its harness and an authenticated profile. Add optional context (up to 2048 bytes) and select **Schedule supervisor**. This authorizes one automatic run, even if the dashboard closes.

- **Ignore successful exits** is on by default. A clean exit marks the watch skipped. Turn this option off to review every outcome, including a successful exit.
- Optionally review unacknowledged quiet alerts or pending tool permissions while the source is running. Set the quiet interval in **Monitor activity** first. The first matching event consumes the watch, including an active alert seen on the next report. The review describes a snapshot that may be out of date by the time the destination has capacity. It cannot answer permission requests or acknowledge alerts.
- A supervisor can have its own optional runtime limit, enforced on the destination. When set, a destination without timer support leaves the review waiting.
- Without these alert triggers, the control plane waits for a source report confirming an exit or a missing session. A network disconnect alone leaves the watch active. Once triggered, the task waits for a fresh destination report with a free session slot and the selected tool. Cancel a watching or waiting task in **Supervision**. To stop a launched supervisor, open its session and use **Stop gracefully**.
- **Review structured provider errors** can trigger the same one-time review for sign-in, quota, rate and context limits or three unclassified error events. The worker matches phrases in structured error records. Ordinary assistant messages and interactive terminal output are excluded. Detection is approximate. A later successful result clears the live indicator but cannot withdraw a triggered review. Session history retains the last reported category.
- The prompt includes the source client name, session ID, a normalized outcome and your notes. It omits the transcript, profile name and raw errors. Notes are stored with the task and passed to the supervisor as part of the prompt. Avoid sensitive information.
- The prompt asks for recommendations only. The harness retains the permissions of its destination profile and may incur charges. Use a restricted profile and working directory. Resource settings from the source session do not transfer to the supervisor.
- **View session** opens the supervisor output. **Save review** records your own summary privately on the operator board. **Draft follow-up** copies the summary into an editable assignment form. Verify the recipient and text before assigning. Supervisor tasks and reviews are excluded from MCP inboxes.

Watches survive control plane restarts. Synaxis records a dispatch before sending it. If dispatch was recorded but queue storage failed or the worker was replaced, the next destination report marks the absent run interrupted. It does not automatically retry a potentially billable run. Use activity monitoring below to configure quiet alerts.

## Activity monitoring

In a running session choose **Monitor activity**. Set a quiet alert, a summary interval, or both. Enter 10 to 86400 seconds per interval. Blank fields turn off the corresponding feature. Saving restarts both timers.

- **Needs attention** links to online sessions without new terminal bytes for the configured duration. Acknowledge once to silence the request for all operators until activity resumes. An optional CPU threshold (1–100%) restarts the quiet timer on samples at or above the threshold. This also delays quiet-triggered supervisor reviews. A quiet session may still be working. Synaxis never stops it or sends keystrokes in response to silence.
- **Activity summaries** report new output bytes, peak sampled CPU and peak resident memory for each completed interval. The most recent interval appears in the session. Expand the interval count in session history to see up to 12. These measurements cannot establish how much of a task is complete.
- The control plane measures activity from client reports even when the dashboard is closed. A five-second reporting gap or server restart clears partial intervals and restarts the quiet timer. Settings and completed summaries survive restarts. Quiet notifications appear in the dashboard only.

## Per-session resource controls

Choose a client and enter CPU percent or memory in MiB before launch. Leave a field blank to omit that limit. CPU is measured in units of one logical core, so 50% means half a core and 200% means two cores. On updated clients, **Adjust limits** changes one value at a time while the session runs. Enter zero to remove that limit. A watchdog can be enabled after launch. A Linux kernel-limited session must have started inside its own group to allow live changes. Reducing a memory limit can terminate processes. The dashboard and history reflect the latest reported settings.

**Fit width** resizes the session PTY to the current terminal panel (24–240 columns, 30 rows). This affects every operator attached to that session. Use it again after rotating a phone or switching displays.

**Clients → Client capabilities** compares the worker build with the replica serving your dashboard connection. Release packages show the source revision. Run `synaxis -version` to see the full revision on either binary. Local builds default to `development`. A difference is a rollout hint. Each tool’s reported features determine which controls are available. The harness table shows detection, task support, structured chat and local sign-in checks. Detection alone cannot confirm an active provider login. Set a **Machine group** in **Session capacity** to filter Clients by a shared label. This label does not change permissions.

Set **Maintenance starts** and **Maintenance ends** in the browser’s local time and choose **Save capacity** to schedule a single launch pause of up to 31 days. Keep worker and server clocks synchronized. The worker persists the window across restarts. Running sessions continue and launches resume at the end unless manual drain remains on. To cancel the scheduled pause, choose **Clear window** and save. Waiting tasks can still expire during maintenance.

**Clients → Session capacity** sets a per-client limit of 1 to 12 concurrent sessions, with 12 as the default. On supporting clients, **Sessions per profile** also limits each harness and profile pair independently. Set it to 0 to use only the client limit. Profile names match regardless of case. Running sessions and pending launches consume slots. Lowering the limit leaves active processes alone. **Drain client** pauses new launches, retries, follow-ups and supervisor launches while existing sessions continue. Wait for the live count to reach zero before maintenance. **Resume launches** restores availability, including for waiting supervisors. The client saves confirmed settings in `~/.synaxis/capacity-NAME.json` and reports them after restart.

**Runtime limit** accepts 1 to 10,080 minutes. The client starts a fresh timer for each run, including follow-ups and retries, and enforces it even when disconnected. Leave it blank for unlimited time. A timeout or **Stop gracefully** sends SIGTERM to the process group and allows ten seconds for cleanup before a forced stop. **Force stop** sends SIGKILL immediately. A stopped or timed-out workflow stage is recorded as failed even when the harness exits cleanly during shutdown.

**Stop thresholds** are available on macOS and Linux clients with `ps`. The client samples the process group every two seconds, even while disconnected. It forcibly stops the group after three consecutive CPU readings or two consecutive resident-memory readings above the threshold. Three consecutive missing readings also trigger a stop. This is a watchdog. Short spikes, detached processes and separate job-control groups can escape it. CPU averaging depends on the host's `ps` implementation. Forced termination can lose unsaved work.

**Kernel limits** require Linux with a delegated [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html) subtree, enabled CPU and memory controllers and permission to launch into a child cgroup. On the client, set `SYNAXIS_CGROUP_ROOT` to that directory before startup. The client probes both controllers and a test launch, then creates a child group for each limited session. It applies `cpu.max` and/or `memory.max` before launching the tool. CPU is throttled. Memory pressure may cause the kernel to kill processes. Swap is not limited separately. These controls are for cooperative workloads, not hostile-code isolation.

If the configured probe fails, the client exits. A failed kernel-limited launch never falls back to a watchdog or an unrestricted process. To exercise the probe in tests, set `SYNAXIS_TEST_CGROUP_ROOT` to a writable delegated subtree and run `go test -run TestDelegatedGroup -v` on Linux.

## Optional exit alerts

Choose one delivery channel across all replicas. To send HTTPS webhooks, set `SYNAXIS_EXIT_WEBHOOK` to the destination URL and leave the Pushover settings empty. For a mounted secret use `SYNAXIS_EXIT_WEBHOOK_FILE` in the server environment. Keep the URL private. Redirects are disabled. The server posts JSON like this example.

```json
{"event":"session.exit","client":"desk","session":"example-id","tool":"Codex","outcome":"exited"}
```

The webhook receives the full session ID. Deduplicate by client and session. Return a 2xx status to acknowledge delivery. HTTP 429 and 5xx responses are retried. Pending deliveries use the currently configured channel.

### Pushover

Set both variables on the control plane or in its Compose `.env` and recreate the service with `docker compose up -d --wait`.

- `SYNAXIS_PUSHOVER_TOKEN` is the API token for your [Pushover application](https://pushover.net/apps/build).
- `SYNAXIS_PUSHOVER_USER` is the destination user or group key. See the [message API](https://pushover.net/api) for account setup.

Leave all channel settings empty to disable external delivery. The dashboard still shows local notifications. With delivery enabled, select **Notify on exit** before starting a session, or toggle it next to the running session. The initial browser preference is off. The control plane sends alerts even when the browser is closed. Pushover requires outbound HTTPS to api.pushover.net. Pushover alerts include the client name, harness, short session ID and a general outcome. They exclude profile names, raw errors and terminal content.

A watch triggers on observed exit, failed launch, forced stop or interruption. An offline client alone does not trigger it. In **History**, filter by Watching, Pending, Accepted or Failed. Counts follow the current session filters. Expand a session to see when each recorded attempt finished and whether the server scheduled a retry, the provider accepted the message or delivery failed. Acceptance does not confirm that a device displayed the alert. Older records can have an attempt count without timestamps. History refreshes every ten seconds while a retained delivery is pending and the page is connected. The server retries network or server failures twice, after 10 and 20 seconds. Pending alerts resume on restart while retained in history. If the provider accepted a request but the response or local status update was lost, a retry may produce a duplicate. Re-enabling delivery sends pending alerts to the currently configured recipient.

## Analytics

Group retained runs by harness, client, requested model, profile, workspace, workflow or local day and month. Select inclusive dates and export the summary as JSON. The dashboard separates estimated USD from provider-reported costs and counts missing reports. Workflow links depend on the current task board. Older attempts can lose that association. The model field records the requested override, which may differ from what a provider used. The dashboard does not infer model prices.

## Session history

In **History**, expand a session and choose **Organize session** to set a shared title, assign a session group, add up to ten tags, pin the record or archive a finished session. Use **Filter by session group** to compare related runs across clients, including the usage totals for matching sessions. Group names use up to 48 letters, digits, hyphens or underscores. Archived entries stay available in **Archived** and **All**. Organizing records does not extend retention. Titles and tags are stored as plaintext metadata.

Open **History** to filter by client, time range, tool, profile, workspace, status or session ID. Expand a row for the timeline. View a retained session or prepare a fresh launch using its recorded settings. Older records may lack the working directory. The server keeps the latest 250 session records per client. It saves the session ID, tool, profile name, explicitly selected working directory, status and observation times, plus requested limits, alert state and retry metadata. It also stores optional monitoring settings and interval aggregates. It excludes terminal input, output, credentials and individual resource samples. Use profile names that are safe to display. The operator can also read these records through `GET /history` with the same bearer key as `/api`.

Updated clients report numeric usage when a structured Codex, Claude Code or Hermes run exits. History sums the matching records, including those beyond the visible page, and shows how many reported a USD cost. Missing values stay unknown. Cache counts are separate because they may overlap input counts. Provider definitions differ. These figures are for comparison, not billing. The client skips malformed records and lines over 256 KiB. Older clients, interactive terminals and text-only Hermes sessions provide no totals.

Times describe when the server first observed a session and when it learned the session had ended. If a client goes offline, the dashboard shows its previously running sessions as **unconfirmed**. When the client reports again, a session missing from its list becomes **interrupted**. This can also happen if the client evicted a session before the server saw its final status.

Compose preserves the `history` volume across `docker compose down` and container upgrades. **Removing the volume with `docker compose down -v` deletes its history.** Outside Docker, the default is `synaxis/history` under the server user's OS configuration directory. Set `SYNAXIS_HISTORY_DIR` to override it. Keep this directory private and outside the web root. Run one server per directory. Removing a client from configuration hides its history on restart and leaves its file on disk.

## Prototype boundaries

- Reconnect snapshots include up to 32 KiB of output per session. Replaying truncated terminal history can lose display state. Keep this to a small fleet. Each client retains up to 12 sessions and evicts finished sessions first. The server rejects new launches when all slots are occupied.
- Live terminal buffers, keystrokes and standalone one-shot prompts stay in memory. Starts without a standalone prompt and stop commands are saved until acknowledged. Reconnection by the same worker process resumes delivery by sequence number. A replacement worker discards the old queue. Check session state before repeating an interrupted request. Quasar displays exit notifications for transitions observed while the page is open.
- CPU and resident memory are sampled every two seconds via ps by process group. Detached children and separate job-control groups can be missed. Reported process-group usage can differ from kernel cgroup accounting.
- Native Android packaging and closed-browser web push are pending.

## Release checks

Run `go test -race ./...` and `CGO_ENABLED=0 go test -tags controlplane ./...`. The web tests use YAML. If the dashboard dependencies are already installed, skip the first two lines.

```sh
yaml_version=$(node -p "require('./web/package-lock.json').packages['node_modules/yaml'].version")
npm install --prefix . --ignore-scripts --no-save --no-audit --no-fund "yaml@$yaml_version"
node --test web/*.test.js
```

For a browser check, build the dashboard, run `npm ci --prefix tests/browser`, set `CHROME` to your local Chrome or Chromium executable and run `tests/browser/run.sh`. The script starts an isolated client with a fixture executable and a loopback server on port 29319. It exercises the operator UI, structured output, workflow creation, mobile navigation and the offline shell. Run with `SYNAXIS_TEST_REPLICAS=1` and Docker to split the dashboard WebSocket, client and API across three servers on ports 29319–29321. The release workflow runs both browser modes and the [failover test](deploy/HA.md).

### Extending a workflow

Owners can use **Extend workflow** in Factory to add a final stage to an active or completed manual workflow. Existing tasks keep their dependencies and approvals. The new task waits for the previous stage to complete and requires separate approval. Plans support up to 12 tasks. Paused, rejected, cancelled and webhook plans cannot be extended.

For tasks after stage one, enable **Skip unless a dependency publishes a commit** (YAML `requireCommit: true`). All dependencies must complete and at least one must publish a Git handoff. Skipping propagates to dependent tasks. Independent branches continue.

**Repeat plan once** expands a draft of up to six tasks into two editable passes. Each starting task in the second pass waits for every task in the first pass. Within the second pass, custom dependencies point to the corresponding copies. All approvals remain in effect.

### Forking chat

In a finished structured Chat, clear search and choose **Fork here** under a reply. Review the retained prompts and answers, remove private information and add the next request. **Prepare new session** opens the launch form without sending anything. The fork uses a new conversation and initially points to the same workspace. Change the directory for filesystem isolation. Tool events and later turns are excluded. The draft must fit in 4096 UTF-8 bytes.

### Client spending thresholds

In **Clients → Session capacity**, set a client budget or a budget applied separately to each harness and profile pair. Zero disables the corresponding check. The control plane checks retained usage before dispatching new manual sessions, follow-ups, scheduled runs and supervisor sessions. Reported USD takes precedence over an estimate. Unpriced runs, history eviction, concurrent launches and work already in progress can result in higher actual spend. Older control planes do not enforce these settings.

An empty New session form can suggest another online client in the same group with more available capacity for the selected harness and existing profile. Confirm the destination and workspace before starting. Clients report uptime and system load where supported. Linux clients also read GPU utilization and optional VRAM usage from DRM drivers that provide `gpu_busy_percent` under `/sys/class/drm`. Unsupported counters are omitted.

Set `SYNAXIS_HOST_HISTORY=1` on a client before starting it or installing its service to keep a one-hour CPU and RAM chart across restarts. Once a minute the client writes up to 60 timestamped readings to a local file under `~/.synaxis`, scoped to the client name and server URL. It includes these readings in host reports. Expiry runs while sampling. Stopping the client or disabling the option leaves its last file on disk. The default chart samples only while Clients is open.
