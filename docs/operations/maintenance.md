[Manual](../README.md#operations) / Operations

# Storage and upgrades

Protect persistent data and understand what survives server or client replacement.

[Single-server storage](#single-server-storage) · [PostgreSQL replicas](#postgresql-replicas) · [Streaming and upgrades](#streaming-and-upgrades) · [Reconnection limits](#reconnection-limits)

## Single-server storage

Compose preserves the `history` volume across `docker compose down` and container upgrades. **Removing the volume with `docker compose down -v` deletes its history.** Outside Docker, the default is `synaxis/history` under the server user's OS configuration directory. Set `SYNAXIS_HISTORY_DIR` to override it. Keep this directory private and outside the web root. Run one server per directory. Removing a client from configuration hides its history on restart and leaves its file on disk.

Back up the whole history directory while the server is stopped, including hidden files. Keep a separate backup of client profiles and recovery keys on their machines.

## PostgreSQL replicas

Read the [migration, backup and restore guide](../../deploy/HA.md) before changing the database or starting a second replica.

## Streaming and upgrades

Upgrade the control plane before upgrading clients. The new server still accepts v0.1.0 clients on the HTTP sync endpoint. The new client needs a server with WebSocket support. Reverse proxies must support WebSocket upgrades on `/events` and `/stream/{name}`.

The dashboard sends its session token or legacy key in the first WebSocket frame. Clients authenticate at the handshake. Terminal output travels as byte deltas with absolute offsets. The dashboard submits input and session commands over HTTP, and the server pushes them to the client. Heartbeats run every two seconds. A client is marked offline after five seconds without a report. Keep the client process running to preserve sessions through a server restart.

## Reconnection limits

- Reconnect snapshots include up to 32 KiB of output per session. Replaying truncated terminal history can lose display state. Keep this to a small fleet. Each client retains up to 12 sessions and evicts finished sessions first. The server rejects new launches when all slots are occupied.
- Live terminal buffers, keystrokes and standalone one-shot prompts stay in memory. Starts without a standalone prompt and stop commands are saved until acknowledged. Reconnection by the same worker process resumes delivery by sequence number. A replacement worker discards the old queue. Check session state before repeating an interrupted request. Quasar displays exit notifications for transitions observed while the page is open.
- CPU and resident memory are sampled every two seconds via ps by process group. Detached children and separate job-control groups can be missed. Reported process-group usage can differ from kernel cgroup accounting.
