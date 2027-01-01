[Manual](../README.md#everyday-use) / Everyday use

# Profiles and provider sign-in

Choose an isolated profile or link one you already use. Sign in again from the dashboard when a provider session expires.

[Sign in from the control plane](#sign-in-from-the-control-plane) · [Link existing accounts](#link-existing-accounts) · [Manage profiles](#manage-profiles) · [Optional local setup](#optional-local-setup)

## Sign in from the control plane

Upgrade both the control plane and client. As the owner, open **Profiles**, choose the client and harness, then select a linked or managed profile or enter a new managed name. From a session, expand **Session information** to sign in again with its current profile.

- **Sign in to Claude Code** runs `claude auth login`. Open the provider link in your browser and submit the authorization code if prompted. Enter passwords only on the provider site.
- **Sign in to Codex** runs `codex login --device-auth`. Follow the device instructions in the panel. The provider account or workspace must allow device authorization.
- **Configure provider** opens the interactive `hermes model` selector.

The worker uses the same profile as a normal launch and automatically checks status after a successful Claude or Codex login. Wait for the verification result in the dialog. If the provider code expired, choose **Try sign-in again** for a fresh code. If the connection dropped, check the profile first to avoid repeating a completed login. A running CLI may need to be restarted to pick up changes. Signing in to a linked profile changes the account used by other processes sharing it.

One sign-in runs per client. The worker cancels it after ten minutes or when its control connection drops. If the control plane switches replicas, check the profile before retrying. The standalone server relays prompts and responses in memory. PostgreSQL replicas share active login state in the encrypted transient client frame in the unlogged live cache. Login output is cleared when the worker reports completion. They are excluded from dashboard snapshots, session history and persistent command queues. **HTTP carries this traffic in clear text.** Use HTTPS or an isolated trusted network.

On macOS, [Claude Code manages its own credential storage](https://code.claude.com/docs/en/authentication). A Keychain write failure can still require attention on the Mac. Synaxis does not unlock Keychain or store the Mac login password.

### Check Hermes usage

When the installed CLI offers `hermes usage --json`, select **Check usage** on an existing Hermes profile. Supported providers return percentage windows and optional reset times. The client discards plan details and raw provider output. A missing report can mean that the selected provider has no usage endpoint. It does not establish whether you are signed in.

## Sign-in monitoring

In **Profiles → Profile defaults**, turn on **Check sign-in every 15 minutes**. The connected client checks one managed profile at a time and posts an Inbox item if the CLI cannot confirm sign-in. Select **Check profile** to review it. Repeated failures keep their original notification until the status changes. Turn off the checkbox to stop monitoring.

For Hermes, set **Provider to check** to your provider ID first. The check runs `hermes auth status <provider>` and uses its explicit login state. When an expiry timestamp is available, Inbox flags a reported expiry within the hour or in the past. Providers may refresh credentials automatically. Codex and Claude checks use their CLI status commands and do not predict expiry. Linked profiles remain manual.

## Link existing accounts

Use **Profiles → Link an existing profile**. Choose a client and harness, give the link an alias and enter the provider directory or choose **Use system default**. Run the generated command locally as the user running that client. The exact client name and server URL select which registration may use the link. For example, with a client called `desk` on the default loopback server, run these commands for a custom Claude directory and the default Codex directory.

```sh
synaxis -client desk -link claude work "$HOME/.claude-work"
synaxis -client desk -link codex personal
```

The next inventory refresh shows **ext-work** for Claude Code and **ext-personal** for Codex. Use **Check sign-in** or **Prepare session**. New managed names cannot start with `ext-`. Existing managed directories with that prefix continue to work.

A link grants operators and jobs using that profile access to run the provider with the local account. The provider can modify its settings, plugins and conversation files. Review the directory and trust the operators before linking. Use a managed profile for untrusted tasks. Synaxis validates the directory and records a private local reference. The profile inventory sends the alias and type. Paths or other sensitive information can still appear in terminal output. The CLI inherits the client user's real home and the selected provider variable (`CLAUDE_CONFIG_DIR`, `CODEX_HOME` or `HERMES_HOME`) in a minimal environment. Defaults are `~/.claude`, `~/.codex` and `~/.hermes`. Shell exports, keychain availability and login state can differ in a background service.

To unlink, stop active sessions and cancel pending work using this alias, then run `synaxis -client desk -unlink claude work`. This removes the reference and leaves provider files alone. Avoid reusing an alias for another account while jobs or continuations reference it. Set `-server URL` on every command for a remote control plane.

## Choose a local CLI default

Select the machine, harness and profile, then choose **Make CLI default**. The selected profile gets a **CLI default** label. On that machine, [run the harness from a terminal](resume.md#share-a-local-terminal) with just `synaxis run codex`, `synaxis run claude` or `synaxis run hermes`. **Clear CLI default** restores the managed `default` fallback. This selection does not change a provider’s system settings or any existing session.

## Manage profiles

Choose a profile under a tool to prepare a session, then review its limits and press Start. Enter a new profile name to create it on launch. Names accept 1–48 letters (ASCII), digits, underscores or hyphens. Clients report up to 64 profile directory names per available tool in alphabetical order, refreshed about every 15 seconds and on launch. Profile discovery skips symlinks and never reads credentials. A listed profile does not imply an active login.

Managed sessions set provider configuration directories, XDG paths and normally `HOME` under `~/.synaxis/profiles/<tool>/<profile>` on the client. On macOS, Claude Code keeps the client account’s real `HOME`, `USER` and `LOGNAME` for Keychain access. `CLAUDE_CONFIG_DIR` still selects the profile. Other tools Claude runs may use the real home directory. This separates file locations only. OS keychains, project configuration and filesystem permissions can still be shared. Verify each provider's login behavior before using real accounts. No credentials are imported from existing profiles. Login prompts and any secrets printed by a CLI are visible to the control plane.

In **Profiles → Profile defaults**, save an optional description, colour, preferred model, reasoning effort, CPU and memory limits. These values are shared with operators. Keep sensitive data out of the fields. Synaxis stores them in `.synaxis-profile.json` inside the isolated profile, so they follow renames and archive restores. **Prepare session** on the profile page loads the defaults. From **New session**, select **Apply profile defaults** to replace the corresponding form values before launch. Project assignments, automatic workflows and existing runs keep their own settings.

To permanently delete an archived profile on a supporting client, choose **Remove archive**, type its exact name and confirm. This removes the entire archived directory including local authentication and configuration. Unmount any nested volumes first. Cancel scheduled jobs referring to that profile. History remains, and future launches can recreate an empty directory.

In **Profiles**, create an empty directory, rename an existing profile or archive and restore it. The client refuses to replace existing destinations or move profiles used by running Synaxis sessions. Close any separate CLI instances first. Moving a profile invalidates existing chat continuations. Scheduled work and historical records keep their original names. Update scheduled jobs before renaming a profile to prevent a new empty profile being created under its old name.

An archive stays on the same machine under `.archived-NAME` with its contents intact. Launches and local setup using that name fail until restored. Archiving does not revoke provider access or remove files. Review any provider-specific paths after a rename.

## Optional local setup

The full client binary also supports local setup and status checks.

```sh
./synaxis -profile setup Codex work
./synaxis -profile status Codex work
./synaxis -profile setup 'Claude Code' review
./synaxis -profile status 'Claude Code' review
./synaxis -profile setup Hermes personal
```

Local setup uses the same profile environment. **Check sign-in** shows the status and check time along with available model names, quota windows or a provider-reported expiry. Raw account output stays on the client. An unconfirmed result can also indicate a CLI error. **Prepare session** fills in the launch controls for review.

## Recover from a sign-in failure

When a structured session reports an authentication failure, open **Inbox → Sign-in → Check profile**. Synaxis selects the affected client, harness and profile. Sign in again if needed and choose **Check sign-in**. A successful check clears earlier sign-in alerts for that profile on that client. The original session keeps its failure details. Review the session before retrying.

These alerts depend on provider errors. They do not predict token expiry. Other provider limits appear under **Provider** with a suggested next step.

## Launch presets

Use a preset to give a managed profile a specific environment or a local MCP server. On the client, save a JSON file in a directory you control, outside the workspace. Set its permissions to `0600` and set `SYNAXIS_PROFILE_PRESETS_FILE` to its absolute path before starting the client or installing its service.

```json
{
  "review": {
    "Tool": "Codex",
    "Env": { "TZ": "UTC", "OMP_NUM_THREADS": "2" }
  },
  "editing": {
    "Tool": "Claude Code",
    "MCP": "/opt/synaxis/bin/editor-mcp"
  }
}
```

Remove the second entry unless you have installed that executable. Restart the client after editing the file. In **Profiles → Profile defaults**, select a preset and save. Choose **Standard** to clear it. Under **MCP servers**, select up to eight additional servers from the client's catalog. Only the executable from each selected entry is used. Environment settings come from the launch preset alone. Uncheck a server and save to remove it from future launches. Existing sessions keep their original tools. If you remove a selected preset, new sessions wait until you choose a replacement or clear it.

- Each client can offer 32 named presets. Use letters, digits, underscores or hyphens, up to 48 characters. The dashboard receives names grouped by harness. Keep secrets out of presets, executable paths and session output.
- Codex, Claude Code and Hermes accept `TZ`, `CI`, `NO_COLOR`, `OMP_NUM_THREADS`, `OPENBLAS_NUM_THREADS` and `MKL_NUM_THREADS` as strings.
- Codex and Claude Code can launch a trusted stdio MCP executable as `synaxis_preset` and additional servers as `synaxis_extra_<name>`. Use an absolute path with no arguments. The executable runs with the client's privileges. Only offer tools you trust operators to select.
- Linked profiles, sign-in, status checks and connections to existing live processes keep their original configuration.

## Claude usage windows

After a structured conversation, choose **Check sign-in** for the same Claude Code profile. If Claude reported a usage fraction and reset time, the profile shows the latest observation for each unexpired window. Checking sign-in does not run a paid prompt. Observations disappear when their sessions leave client memory. A missing window means usage is unknown.
