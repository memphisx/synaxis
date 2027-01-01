[Manual](../README.md) / [Clients](clients.md)

# Update a Synaxis client

Upgrade the control plane first. Check **Clients** for work that must finish. Updating replaces the executable at the path recorded in the Synaxis user service. It preserves pairing, profiles, the service definition and launch settings. Without a managed service, the updater replaces its own executable and you restart the foreground client yourself.

## First upgrade from a legacy client

Old versions cannot confirm that the service is idle. Enable drain under **Clients → Session capacity**, wait for all sessions and sign-ins to finish, and verify the service path. From a trusted checkout with Go installed, run this once as the service user.

```sh
go run . update --build --bootstrap
```

Use bootstrap only after checking the machine is idle. It permits a legacy service to skip the missing idle acknowledgement. It cannot override a busy response. Confirm the client reconnected before clearing drain. The newly built binary supports subsequent updates directly.

## Development builds

From the repository root, run the installed executable. The build uses the current worktree, including local modifications. It does not fetch or commit changes.

```sh
./synaxis update --build
```

To install an already compiled client, use `synaxis update --local /absolute/path/to/synaxis`. Only provide a binary you trust. The updater executes its version and compatibility probes. Keep the replacement separate from the installed file so rollback can retain the old binary.

## Published releases

```sh
synaxis update check
synaxis update --when-idle
synaxis update --version v1.2.3
synaxis update history
synaxis update rollback
```

Replace the example tag with a published stable version. The updater reads release metadata and the tagged commit from GitHub, verifies the platform archive against the published SHA-256 digest and checks the executable's build revision. This trusts GitHub and the release publisher. For independent verification, [require a publisher signature](#require-a-publisher-signature). A service upgrade also checks for the update protocol before replacing anything. Older releases without that protocol require a manual installation.

Development builds are protected. Use `synaxis update --switch-to-release` to explicitly switch to stable releases. The default update refuses a busy service. Add `--when-idle` to pause new launches while existing sessions finish. A running terminal counts as work even when it is waiting for input.

## Service recovery

```sh
synaxis service status
synaxis service restart
synaxis service restart --when-idle
```

The updater stages the replacement beside the executable and saves the old binary as `synaxis.previous`. A failed restart or missing connection acknowledgement within 40 seconds triggers restoration and a restart attempt. A network outage can also cause rollback. Check the reported build and service status afterwards. A manual rollback to a legacy binary can verify only process startup. History keeps the most recent 20 local results.

## Dashboard and scheduled updates

Choose a policy locally on each release service. Manual is the default.

| Command | Effect |
|---|---|
| `synaxis update policy` | Show the current policy |
| `synaxis update policy manual` | Disable automatic checks and dashboard updates |
| `synaxis update policy managed` | Check stable releases every six hours and accept owner requests |
| `synaxis update policy automatic` | Also start an update during a configured maintenance window |

Set the window in **Clients → Session capacity**. The client checks that the window is still open before replacing the binary. Automatic attempts are limited to one per release. After a failure review the service and retry manually. Scheduled jobs on different machines run independently. Stagger their windows when capacity matters.

Open **Clients → Client updates** for individual updates or a rolling batch. Review the machines and release tags, select one to four concurrent updates and choose **Start update**. The control plane saves the queue and dispatches updates as clients report. You can close the dashboard. **Stop dispatch** leaves running jobs alone. A failed update or a 30-minute wait stops further dispatch and leaves running jobs alone. Review failures in Inbox or update history.

A dashboard request can only select the stable tag the client has advertised. It cannot upload a binary, supply a download URL, build source, or override local policy. The updater needs the user's launchd domain on macOS or a systemd user manager with systemd-run on Linux.

## Update a provider CLI

A service user can approve a dedicated executable for each installed provider. Choose an executable you control that updates only that provider, runs without a prompt and exits with a nonzero status on failure. The client runs it without arguments, from the service user's home directory with only HOME, PATH and LANG. Do not approve a generic shell or an executable writable by another user.

```sh
synaxis harness allow codex /absolute/path/to/update-codex
synaxis harness disable codex
```

Provider names are `codex`, `claude` and `hermes`. In **Clients → Install or update a harness**, select the provider and confirm the update. The service refuses busy clients and blocks launches while the installer runs. It checks the CLI version afterwards and refreshes capabilities. An installer has ten minutes. Its output stays out of the dashboard. Rollback for a provider is handled by its package manager.

## Require a publisher signature

By default, release verification trusts the archive digest and commit published by GitHub. To require a separate signature, install the publisher's independently verified Ed25519 public key in `~/.synaxis/publisher.pem` as a regular PEM public key file. It must not be writable by other users. Run `synaxis update check` to see the active policy. The same check applies to manual, scheduled and dashboard release updates. Local builds, trusted local files and rollback use local artifacts.

A pinned client refuses a release without a valid signature. Only enable pinning after the publisher has made signed releases available. Obtain the public key separately from the download channel. A release cannot rotate the pinned key.

Publishers sign the exact bytes of `SYNAXIS-SHA256`. The first line is the stable version tag including the leading v, followed by a newline and the contents of SHA256SUMS. Each archive entry uses lowercase hexadecimal SHA-256, two spaces and the archive basename. Publish the manifest and its raw 64-byte Ed25519 signature as `SYNAXIS-SHA256` and `SYNAXIS-SHA256.sig`. Keep the private key outside the repository and client machines.
