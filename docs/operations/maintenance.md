[Manual](../README.md#operations) / Operations

# Storage and upgrades

Protect persistent data and understand what survives server or client replacement.

[Single-server storage](#single-server-storage) · [PostgreSQL replicas](#postgresql-replicas) · [Streaming and upgrades](#streaming-and-upgrades) · [Reconnection limits](#reconnection-limits)

## Single-server storage

Compose preserves the `history` volume across `docker compose down` and container upgrades. **Removing the volume with `docker compose down -v` deletes its history.** Outside Docker, the default is `synaxis/history` under the server user's OS configuration directory. Set `SYNAXIS_HISTORY_DIR` to override it. Keep this directory private and outside the web root. Run one server per directory. Removing a client from configuration hides its history on restart and leaves its file on disk.

Back up the whole history directory while the server is stopped, including hidden files. Keep a separate backup of client profiles and recovery keys on their machines.

### Make and check an offline copy

Stop the standalone server first. Use the same Synaxis build as the stopped server. With a native installation, replace the example paths with your history directory and a new directory on private backup storage.

```sh
synaxis -backup-state /srv/synaxis/history /backup/synaxis-01
synaxis -verify-state /backup/synaxis-01
```

With Compose, create a private destination on the Docker host. The container runs as UID 65532 by default and needs write access to that destination. For example, on Linux with the default UID mapping, run these commands from the Compose directory.

```sh
sudo install -d -m 700 -o 65532 -g 65532 /srv/synaxis-backups
docker compose stop control-plane
docker compose run --rm --no-deps -v /srv/synaxis-backups:/backup control-plane -backup-state /data /backup/synaxis-01
docker compose run --rm --no-deps -v /srv/synaxis-backups:/backup:ro control-plane -verify-state /backup/synaxis-01
docker compose start control-plane
```

The copy includes recognized state files, including account, pairing, project files and host samples. Protect it as sensitive data. Store deployment settings and client profiles separately. Verification parses present files. It cannot detect a missing file or prove that the source was stopped. A failed copy can leave a directory marked `.incomplete`. Use a new destination for the next attempt.

For a restore drill, copy the backup again into a new directory using the same backup command. Start one isolated server with `SYNAXIS_HISTORY_DIR` pointing at that directory, or mount it as `/data` in a separate container. Disable external notifications and keep clients disconnected. Verify account access, projects, attachments and session history. Preserve the original directory until you have validated the restored instance. To roll back, stop the restored instance and switch back to the original directory. Changes made after the copy will not be present in the backup.

## PostgreSQL replicas

Read the [migration, backup and restore guide](../../deploy/HA.md) before changing the database or starting a second replica.

## Streaming and upgrades

Upgrade the control plane before upgrading clients. The new server still accepts v0.1.0 clients on the HTTP sync endpoint. The new client needs a server with WebSocket support. Reverse proxies must support WebSocket upgrades on `/events` and `/stream/{name}`.

The dashboard sends its session token or legacy key in the first WebSocket frame. Clients authenticate at the handshake. Terminal output travels as byte deltas with absolute offsets. The dashboard submits input and session commands over HTTP, and the server pushes them to the client. Heartbeats run every two seconds. A client is marked offline after five seconds without a report. Keep the client process running to preserve sessions through a server restart.

## Reconnection limits

- Reconnect snapshots include up to 32 KiB of output per session. Replaying truncated terminal history can lose display state. Keep this to a small fleet. Each client retains up to 12 sessions and evicts finished sessions first. The server rejects new launches when all slots are occupied.
- Live terminal buffers, keystrokes and standalone one-shot prompts stay in memory. Starts without a standalone prompt and stop commands are saved until acknowledged. Reconnection by the same worker process resumes delivery by sequence number. A replacement worker discards the old queue. Check session state before repeating an interrupted request. Quasar displays exit notifications for transitions observed while the page is open.
- CPU and resident memory are sampled every two seconds via ps by process group. Detached children and separate job-control groups can be missed. Reported process-group usage can differ from kernel cgroup accounting.

## Change the owner password

Sign in as the owner and open **Settings → Owner password → Change password**. Confirm the current password and enter the new password twice. Saving signs all dashboard users out across replicas. Paired clients, running sessions, service keys and deployment keys remain unchanged. After restoring an older backup, change the restored password again.

## Owner two-step verification

Upgrade every control plane before enabling this option. Older builds cannot read an enrolled owner record. Use HTTPS, keep replica clocks synchronized and remove the legacy operator key from every replica. Verify ordinary password sign-in first.

In **Settings → Owner password**, choose **Set up authenticator**. Scan the QR code in an authenticator app. Store the recovery code separately from your password. Enter your current password and the six-digit code, then choose **Enable and sign out**. Use a fresh code on your next sign-in. The code used for enrollment cannot be used again.

The recovery code works once with your password. Using it turns off two-step verification and signs out other dashboard sessions. Enroll again immediately. To turn off verification before switching devices or rolling back to an older release, use your password and a fresh code under **Disable two-step verification**.

This protects owner password sign-in. Viewer and reviewer accounts, service keys and paired clients remain independent. The authenticator secret is part of the account record in storage and backups. Restrict access to both.
