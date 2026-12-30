# Synaxis

Synaxis is a LAN control plane for managing AI coding agents across multiple machines from one dashboard. One Go binary runs in server or client mode. The server serves a Vue 3 and Quasar dashboard themed with [Etesian Design](https://github.com/Etesian-design/design). Clients open outbound HTTP connections and launch installed CLI tools in 100 × 30 pseudo-terminals. The browser renders terminal bytes with xterm.js.

## Local trial

Use macOS or Linux with Go 1.27.4, cgo, a C compiler and Node 24 with npm. Run from the repository root. The web project maps the Etesian scope to GitHub Packages. Configure npm read access for npm.pkg.github.com in your user npm configuration if needed. Keep registry credentials outside this repository. The Etesian packages are pinned to 0.20.1 and declare AGPL-3.0-only.

```sh
(cd web && npm ci && npm run build)
go test ./...
go build -o synaxis .
operator=$(openssl rand -hex 32)
client=$(openssl rand -hex 32)
SYNAXIS_ADMIN="$operator" SYNAXIS_CLIENTS="desk=$client" ./synaxis &
server_pid=$!
printf 'Operator key: %s\n' "$operator"
SYNAXIS_KEY="$client" ./synaxis -client desk
```

Open http://127.0.0.1:8080 and enter the operator key. Select a tool, name a profile and start a session. Click the terminal to type. Stop forcibly terminates the process group. Prefer exiting normally to save work. Ctrl-C stops the foreground client. Run `kill "$server_pid"` to stop the server.

Clients use their launch directory as the working directory. Run the client from the project you want the harnesses to work in. It discovers `codex`, `claude` and `hermes` via PATH. Add `-shell` to offer /bin/sh. Harnesses can themselves run commands even with this flag off.

## Multiple machines

Set SYNAXIS_CLIENTS to comma-separated name=key pairs and bind the server with `-listen 192.168.1.10:8080` using your actual LAN address. Give each machine only its own SYNAXIS_KEY and run e.g. `./synaxis -client desk -server http://192.168.1.10:8080`. Use distinct randomly generated keys of at least 24 characters and unique client names. Names and profiles accept 1–48 ASCII letters, digits, hyphens or underscores.

**HTTP exposes keys, keystrokes and terminal output to anyone able to intercept traffic.** Use loopback or an isolated trusted network. Keep the server and its web assets under a separate account from editable workspaces. Use dedicated low-privilege client accounts. Anyone with the operator key can control all clients.

Each session gets HOME, CODEX_HOME, CLAUDE_CONFIG_DIR and HERMES_HOME pointing at `~/.synaxis/profiles/<tool>/<profile>` on that client, with private XDG paths and a minimal environment. Authenticate inside the session. This separates file locations only. OS keychains, project configuration and filesystem permissions can still be shared. Verify each provider's login behavior before using real accounts. No credentials are imported from existing profiles. Login prompts and any secrets printed by a CLI are visible to the control plane.

## Prototype boundaries

- Clients poll every 300 ms and the dashboard every 350 ms. Snapshots include up to 32 KiB of output per session. Replaying truncated terminal history can lose display state. Keep this to a small fleet. Each client retains up to 12 sessions and evicts finished sessions first. Extra launches at capacity are ignored.
- Server state is in memory. A client reconnects with its current sessions after a server restart. Queued commands can be lost. Quasar displays exit notifications for transitions observed while the page is open.
- CPU and resident memory are sampled every two seconds via ps by process group. Detached children and separate job-control groups can be missed. There is no limit enforcement.
- Planned work includes streaming with reconnect support, durable monitoring and Pushover, platform-specific resource limits, permission-scoped MCP delegation, review and summary workflows, PWA and Android packaging.
