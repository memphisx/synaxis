[Manual](../README.md#operations) / Operations

# Troubleshooting

## Check system health

As the owner, open **Settings → System health → Check health**. The check reads account storage on the replica that handled your request. The dashboard counts connected clients reporting history, recovery, capacity or usage storage errors. A different client build can be expected during an upgrade. Use **Download report** to save the platform, build, runtime, check time, uptime and counts without machine names or conversation data. A successful read does not test writes or the other replicas.

## The dashboard asks for an operator key on first use

A fresh installation opens account creation. Check whether the server has `SYNAXIS_ADMIN` or `SYNAXIS_ADMIN_FILE` configured, including through Compose. These enable legacy access independently of the database. If this is an existing installation, follow the [account migration steps](../install/accounts.md#upgrade-from-an-operator-key) before changing those settings. Clearing the database loses state and leaves environment settings in place.

## A client cannot connect

1. From the client machine, open the exact server URL in a browser. On another machine, `127.0.0.1` points back to that machine. Check the [LAN binding](../install/docker.md#connect-over-a-lan).
2. Check `/livez` and `/readyz` on the same server. A live server can still be waiting for its database. For Docker, inspect `docker logs synaxis` or `docker compose logs control-plane`.
3. If the dashboard works but the client disconnects, check the reverse proxy supports WebSocket upgrades on `/stream/{name}` and `/events`.
4. Repeat the [pairing command](../install/clients.md#pair-a-client) with the same server address and client name. Approve a new request only after comparing the codes.

## A tool or profile is missing

Run the CLI’s version command as the user who runs the client. A login service captures PATH at installation. If the CLI moved, review the [service configuration](../install/clients.md#start-the-client-at-login). Restart the client after active runs finish so it probes the CLI again.

A profile directory and an authenticated account are separate things. [Link the existing profile](../workspace/profiles.md#link-existing-accounts) or sign in to the selected managed profile. If Claude Code reports a locked macOS Keychain, verify access in the Mac user session that runs the client.

## An existing conversation is missing

The Codex inventory lists threads loaded by the shared local app server. It is not an inventory of every terminal on the host. Check the [discovery requirements and provider browser](../workspace/resume.md) for the profile that started the conversation.

## A project is missing or a launch is blocked

Run `synaxis scan -recursive -dry-run ~/Git` on the client, substituting your projects directory. A Git repository alone does not qualify. Check for a supported [harness directory](../workspace/projects.md#import-projects-from-a-client). A dry run only previews results.

For a disabled role, confirm the client is online, the CLI is installed and the profile is active. Compare the absolute folder path with the [launch root](../workspace/git.md#workspace-discovery) on that client.

## Notifications stop when I close the browser

Browser notifications need a connected tab. For delivery after closing it, [configure a server channel](notifications.md) and enable the watch for the session or project. In a replicated deployment check that every server uses the same channel.
