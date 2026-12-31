[Manual](../docs/README.md#installation) / Installation

# Running multiple Synaxis control planes

See the [Kubernetes guide](KUBERNETES.md) for deployment steps.

Every replica serves the dashboard, API, MCP task requests and client sockets. Send requests directly to any healthy replica. A worker can connect to one server and an operator to another. Use a stable service address with WebSocket support. Neither session affinity nor a dedicated proxy is required.

## Shared state

Set `SYNAXIS_DATABASE_URL` or `SYNAXIS_DATABASE_URL_FILE` on every server. Use the same dedicated PostgreSQL database, credentials, cluster and client keys, MCP configuration and notification settings across replicas. Use a single writable database endpoint supporting session connections for LISTEN. Allow up to 16 pooled connections plus a listener per replica, including temporary replacements. The database role must be able to create and migrate tables, indexes and views. The file-backed mode is for a single process only.

- Every server reads a consistent snapshot for each operation. Workflow changes and the corresponding commands commit together. PostgreSQL notifications wake socket writers. Timed reads recover current state after missed notifications. There is no event-by-event replay of transient output.
- Commands are ordered per client process. Interactive launches, delegated launches and stops survive server replacement. The same worker ignores duplicate sequences and acknowledges applied commands. A different worker process cannot inherit pending commands. Confirm the outcome of a timed-out HTTP submission before resubmitting it.
- The live client cache uses an unlogged table. Frames include terminal bytes, pending interactive input, standalone prompts and permission details. They are encrypted with AES-GCM using a key derived from the cluster secret. Entries expire 30 seconds after the last report and are periodically removed. Database storage may retain deleted ciphertext. Protect the cluster key, exclude unlogged data from backups and coordinate key rotation across all replicas. Disconnected workers are offline after five seconds. After cache loss, workers reconnect with their retained output. Interactive input and standalone prompts are excluded from durable replay.
- A notification sender takes a time-limited claim before contacting the provider. A crash after external delivery can cause a retry. Configure providers consistently.
- A database outage affects all replicas. Arrange database failover and off-host backups separately. The process health check is `/livez`. Readiness at `/readyz` checks database connectivity. Synchronize host clocks.

## One-time migration from the previous PostgreSQL format

**Do not roll directly from v0.4.0 to this schema.** Stop all previous control planes first. Drain pending work and verify an off-host backup. Test the upgrade on a restored copy in an isolated environment with notifications disabled. Keep the existing service address when switching deployments.

The first new server migrates history, queued work, projects and tasks in one transaction. Concurrent startup is protected by a short migration lock. Old rows are preserved in `synaxis_legacy_v0` when present. The old table name becomes a compatibility guard. Rollback to the old binary requires restoring the pre-upgrade database in isolation. That backup excludes subsequent writes.

## Dashboard accounts and cluster key transition

For a fresh installation, set the same random `SYNAXIS_CLUSTER_KEY` or `SYNAXIS_CLUSTER_KEY_FILE` on all replicas. The examples use a mounted secret for live cache encryption. It cannot sign in to the dashboard. Restrict access until you create your account through any replica. PostgreSQL stores the operator record and coordinates first sign-in. Login sessions use an unlogged table and may require a new sign-in after database recovery.

Existing installs should retain their original `SYNAXIS_ADMIN_FILE` or `SYNAXIS_ADMIN` throughout the upgrade. The old secret remains the cache key when no explicit cluster key is set. Authorize setup with the old operator key and verify password sign-in. Then replace the admin setting with the corresponding cluster key setting pointing to the same secret in one configuration change. This preserves live cache compatibility and removes key-based dashboard access once all replicas have switched. Do not configure the same value for both settings at once. The deployment manifests assume fresh setup.

## Move existing state

For file-backed installations, stop the old writer, wait for commands to settle and back up its history volume. Import once **before starting any replica**. Omitting this step starts an empty database. The URL in the file must be reachable from the migration container. Replace the volume name if you changed the Compose project name.

```sh
docker volume inspect synaxis_history
docker run --rm --mount type=volume,src=synaxis_history,dst=/import,readonly \
  --mount type=bind,src=/secure/database-url,dst=/run/db,readonly \
  -e SYNAXIS_DATABASE_URL_FILE=/run/db "$SYNAXIS_IMAGE" -import-state /import
```

The image runs as UID 65532 and needs read access to mounted files. Import validates the files and refuses an initialized destination. Start a compatible server to complete migration.

## Backups and recovery checks

Use a dedicated empty target database for restore. The following examples use PostgreSQL service definitions outside the repository.

```sh
pg_dump --format=custom --no-unlogged-table-data --file=synaxis.dump 'service=synaxis_source'
pg_restore --exit-on-error --no-owner --dbname='service=synaxis_recovery' synaxis.dump
```

Run `scripts/test-failover.sh IMAGE` to exercise concurrent operators, WebSockets, command acknowledgements, stage approval, alert claims, process loss and a separate restore with a disposable PostgreSQL 17 database. By default a second image only seeds the legacy import format. Run the script on a development host with Docker, Go, Python 3 and curl.

For a rolling rehearsal, choose a baseline that supports the same database schema and worker protocol. Run this on a disposable Docker host.

```sh
SYNAXIS_TEST_ROLLING=1 scripts/test-failover.sh CANDIDATE_IMAGE BASELINE_IMAGE
```

The script starts three baseline servers, upgrades them one at a time, rolls back and upgrades again. It checks a surviving endpoint during each replacement and checks the session, task and history through each replacement. A command queued before the rollout must still arrive after the final upgrade. The regular failure and restore checks follow.

This covers common operations across versions on one host. Keep new features disabled during a mixed rollout. Older writers may drop fields they do not understand. Test host loss, routing, database failover and the exact release images separately.

### Standby promotion and load checks

Use a local Docker daemon with space for two disposable PostgreSQL clusters. Both drills use the script's isolated network and temporary databases.

```sh
SYNAXIS_TEST_PROMOTION=1 scripts/test-failover.sh IMAGE
SYNAXIS_LOAD_DURATION=60s scripts/test-failover.sh IMAGE
```

Promotion starts a streaming standby from a physical base backup and waits for it to replay a known WAL position after the task and pending command have been written. The script removes its disposable primary, promotes the standby and moves the test DNS alias. It measures whole seconds until all three APIs report the worker and original session again. The subsequent command, acknowledgement and restore checks run on the promoted database. Cached live frames must refill and operators may need to sign in again. A lagging standby can lose later writes. Test the intended provider's promotion and fencing separately.

The load check runs the local Go code with three independent control planes in one test process. It sends 4 KiB per session across eight sessions per batch and waits for both WebSocket viewers on separate replicas before sending another batch. It checks every offset and byte and reports throughput and batch latency. Choose a duration from 1s to 30m. This measures a closed-loop workload without browser rendering or real network delays.
