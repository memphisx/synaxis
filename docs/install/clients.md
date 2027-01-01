[Manual](../README.md#installation) / Installation

# Install and pair clients

Connect macOS and Linux machines to the dashboard and optionally start the client at login.

[Update a running service or local build](updates.md) · [Install from a release](#install-from-a-release) · [Install from a checkout](#install-from-a-checkout) · [Pair a client](#pair-a-client) · [Start the client at login](#start-the-client-at-login) · [Static registration](#static-registration) · [Check available tools](#check-available-tools)

## Install from a release

[Download and verify the binary](../start.md#2-install-the-client) without cloning the repository. The commands below assume `synaxis` is on your PATH. Use `./synaxis` from the extracted directory otherwise.

## Install from a checkout

Download the matching archive and `SHA256SUMS` from the same Synaxis release. The automatic main-branch release job packages macOS (`darwin`) and Linux clients for Intel/AMD 64-bit (`amd64`) and ARM64 (`arm64`). The current Linux build is statically linked and uses the kernel’s devpts interface. Older archives through v0.12.0 require glibc. Run the installer from the repository root.

```sh
scripts/install-client.sh ~/Downloads
```

If `~/.local/bin` is outside your PATH, use `~/.local/bin/synaxis` for the pairing command. The installer verifies the archive against the supplied checksum file and replaces the current user's binary. Obtain both files from a trusted release. Restart clients after active sessions finish. To package the current host from source, run `scripts/package-client.sh`. Release checksums are generated in CI.

## Pair a client

Use matching builds of the server and client with pairing support. On the machine running your harnesses, run the command from **Clients → Pair a client**. Replace the example address with the one you use to reach Synaxis. Use a unique name for each machine.

```sh
synaxis -client desk -server http://control-plane.local:8080
```

1. Sign in as the owner. Open **Clients** and compare the eight characters displayed next to the request with the terminal. Approve only a matching request you started. The request expires after five minutes.
2. Leave the client running. It connects automatically. Restart with the same command to reconnect. An interrupted approval can be resumed by repeating the command.
3. To remove access, open **Clients → Paired clients**, choose **Revoke** and confirm. Running local processes may continue. A revoked name stays reserved to protect its history and commands. Register a replacement under a new name.

The client creates its own random credential and stores it under `~/.synaxis` with mode `0600`, scoped to the server URL and name. Keep that directory private. The server stores the digest in PostgreSQL or the history directory. Pairing requires no stack update. HTTP exposes traffic to the network, including the client credential on connection. Use a trusted LAN or HTTPS. Paired clients can receive workflow assignments, scheduled runs and supervisor reviews. Pairing grants no MCP access and leaves the host shell disabled. Explicit `SYNAXIS_KEY` or `SYNAXIS_KEY_FILE` values continue to use static registration.

## Check a failed launch

Check the client name and profile on the session. A Synaxis-managed profile named `default` or `Personal` has its own sign-in. For an account already used in a terminal, choose **Profiles → Link an existing profile**, select the system directory option and run the displayed command on that machine. Choose the resulting `ext-` profile in **New session**. On macOS, linking the Claude system default leaves `CLAUDE_CONFIG_DIR` unset so Claude can use its normal sign-in. An explicit folder uses its own credential scope.

Use **Check sign-in** for that exact profile. Success confirms the CLI sees a local login. It does not confirm a model request will succeed. A provider connection error can occur while the Synaxis client remains online.

Clients write diagnostics to `~/.synaxis/client-NAME.log` under the service account, including when launchd discards standard error. Replace NAME with the client name. The log rotates at 1 MiB and keeps one previous file with the suffix `.1`. Match the session ID from **Session information** to the launch stage, provider issue and exit status. Codex App Server failures include an HTTP status when recognized. The client does not copy prompts or raw provider responses into these session diagnostics. Earlier versions cannot reconstruct a missing log.

## Local terminal access

After v0.11.0, the client enables [local run and attach](../workspace/resume.md#share-a-local-terminal) by default. This lets other processes under your OS account start and control interactive harness sessions. To opt out, uncheck **Enable local run and attach** when copying the command or pass `-local=false` when starting or installing the client. Remote machine shell access still requires `-shell`.

## Start the client at login

Use the installed binary as your normal user. This creates one launchd LaunchAgent on macOS or one systemd user unit on Linux. Select **Start at login** under **Clients → Pair a client** to get the service command. A first install waits for dashboard approval when there is no existing key. If you already paired in the foreground, stop that process first. Installing with the same name and server reuses its credential. For a static registration, put the client key alone in `~/.synaxis/client.key` with permissions `0600`. Keep the directory private. A foreground client can also read this file via `SYNAXIS_KEY_FILE` instead of `SYNAXIS_KEY`.

```sh
# Preview the generated unit before installation
~/.local/bin/synaxis -service print -client desk -server http://control-plane.local:8080
~/.local/bin/synaxis -service install -client desk -server http://control-plane.local:8080
~/.local/bin/synaxis -service status
```

The service uses the installing user's home as its working directory. Installation captures absolute PATH entries and the optional SYNAXIS_WORKSPACE_ROOT and SYNAXIS_RESUME_KEY_FILE paths. Run from a shell where your harness commands are available. Pass `-shell` explicitly at install time only if you want remote shell access. The generated service references the key file and never embeds its contents.

Stop the foreground client first. Installation starts the service and refuses to replace an existing file. If activation fails, inspect the user service manager and remove the generated service before reinstalling. Wait for running sessions to finish before using `~/.local/bin/synaxis -service uninstall`. This stops the service and removes its definition. It preserves the binary, profiles and key. Reinstall to change launch options. Service lifetime outside a login session depends on the host's user service configuration.

## Static registration

For optional static registration, set SYNAXIS_CLIENTS to comma-separated name=key pairs and bind the server with `-listen 192.168.1.10:8080` using your actual LAN address. Give each machine only its own SYNAXIS_KEY and run e.g. `./synaxis -client desk -server http://192.168.1.10:8080`. Use distinct randomly generated keys of at least 24 characters and unique client names. Names and profiles accept 1–48 ASCII letters, digits, hyphens or underscores.

**HTTP exposes passwords, keys, keystrokes and terminal output to anyone able to intercept traffic.** Use loopback or an isolated trusted network. Keep the server and its web assets under a separate account from editable workspaces. Use dedicated low-privilege client accounts. Anyone with the operator key can control all clients.

## Check available tools

In **Clients**, select the machine and expand **Install or update a harness**. Choose Codex, Claude Code or Hermes. The guide shows the version the client reported and links to the provider’s instructions. An offline machine shows its last report. Run installation commands on that machine as the client user. Let current sessions finish before upgrading or restarting the client. After reconnecting, confirm the version and open **Profiles** to sign in.

Run `synaxis doctor` as the client user before pairing or after an upgrade. It checks the current shell's PATH, runs each harness with `--version` and provider-specific `--help` probes in temporary homes to check structured chat and resume support, validates [launch presets](../workspace/profiles.md#launch-presets) and workspace settings, and checks the connection and CLI defaults of any local brokers it can reach. A background service may have a different PATH.

The command exits with status 1 if every harness is missing, a checked setting is invalid, or a detected client is disconnected or has an unavailable default. A missing broker is normal before setup or with local terminals disabled. Check provider sign-in separately in **Profiles**.

The client discovers `codex`, `claude` and `hermes` via PATH. Add `-shell` to offer /bin/sh. Harnesses can themselves run commands even with this flag off.

**Clients → Client capabilities** compares the worker build with the replica serving your dashboard connection. Release packages show the source revision. Run `synaxis -version` to see the full revision on either binary. Local builds default to `development`. A difference is a rollout hint. Each tool’s reported features determine which controls are available. The harness table shows detection, task support, structured chat and local sign-in checks. Detection alone cannot confirm an active provider login. Set a **Machine group** in **Session capacity** to filter Clients by a shared label. This label does not change permissions.
