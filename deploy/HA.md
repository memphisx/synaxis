# Rolling Synaxis updates on Docker Swarm

Use [docker-stack.yml](../docker-stack.yml) for an active/standby control plane. Keep the ordinary Compose deployment for a single instance. Do not scale the file-backed service or share its JSON volume between writers.

## Traffic and state

```mermaid
flowchart LR
  UI[Operator] --> GW[Swarm ingress and two HAProxy tasks]
  Clients[Clients and MCP] --> GW
  GW -->|ready| A[Active control plane]
  GW -. readiness probe .-> B[Standby]
  A -->|lock and state| DB[(PostgreSQL primary)]
  B -->|try lock| DB
```

- Only the gateway publishes a port. The gateways discover control planes by DNS and check `GET /readyz`. Standbys answer `GET /livez` but reject application traffic with 503. Do not point clients directly at the replicated service.
- One PostgreSQL session holds a database-scoped advisory lock. History, monitoring, alert delivery state, tasks, supervision and factory stages use that same connection. A standby loads committed state after winning the lock. A failed database heartbeat terminates the process so Swarm can restart it. Only the active replica dispatches Pushover alerts.
- Use a dedicated database with a single writable primary and a stable endpoint. The role needs permission to create and maintain the `synaxis_state` table. Use a direct connection or a session-pooling proxy. Transaction pooling breaks session lock ownership. Configure connection timeouts and transport security according to your database deployment.
- PostgreSQL availability and fencing of former database primaries are external requirements. A single database host is a single point of failure. Never run two independent primaries. Keep backups and test recovery.

## Deploy

1. Provide a Swarm with capacity for two control planes, two gateways and at least one overlapping replacement. Spread workers across failure domains with the `zone` node label. Placement preferences are best effort. Check actual distribution after deployment.
2. Prepare three private files outside this repository. The admin file contains the operator key, the clients file contains the same comma-separated name/key pairs as Compose, and the database file contains a PostgreSQL connection URL. Use unique random keys of 24 or more characters. Keep the same identities across replicas.
3. Run the following from the repository root on a manager. Choose an image tag or digest that includes cluster support. Swarm stack deploy reads the exported shell environment.

```sh
docker secret create synaxis_admin /secure/admin
docker secret create synaxis_clients /secure/clients
docker secret create synaxis_database /secure/database-url
export SYNAXIS_IMAGE="ghcr.io/memphisx/synaxis:${VERSION:?Set VERSION to the published tag}"
export SYNAXIS_PORT=8080
docker stack config -c docker-stack.yml >/dev/null
docker stack deploy --with-registry-auth -c docker-stack.yml synaxis
docker stack services synaxis
docker service ps synaxis_control-plane
```

The sample publishes HTTP on the Swarm ingress network. Restrict it to a trusted LAN or put TLS termination in front of both HTTP and WebSockets. Keep the gateway address stable for clients, browsers and MCP. Use a load balancer or failover address in front of multiple Swarm nodes if individual node loss must be tolerated.

Optional MCP and Pushover settings use environment values in this example, visible to Swarm managers. To mount them as secrets instead, replace each variable with its corresponding `_FILE` path and grant the control plane access to that secret. Never configure both sources.

## Move existing state

Stop the old writer, wait for commands to settle and back up its history volume. Import once **before starting the stack**. Omitting this step starts an empty database. The URL in the file must be reachable from the migration container. Replace the volume name if you changed the Compose project name.

```sh
docker volume inspect synaxis_history
docker run --rm --mount type=volume,src=synaxis_history,dst=/import,readonly \
  --mount type=bind,src=/secure/database-url,dst=/run/db,readonly \
  -e SYNAXIS_DATABASE_URL_FILE=/run/db "$SYNAXIS_IMAGE" -import-state /import
```

The image runs as UID 65532 and must be able to read the mounted files. Import acquires the leadership lock, validates history and board files and writes them in one transaction. It refuses an active or populated destination. Keep the original backup. The old file volume receives no further updates after cutover.

## Roll forward and back

Change the exported image version and redeploy the stack. The control plane uses `start-first`, one task at a time, with failure rollback. Watch `docker service ps synaxis_control-plane` and check `/readyz` through ingress. To roll back the service manually, use `docker service rollback synaxis_control-plane` only if the previous version understands the current database format. Do not roll back to a file-only image. Version Swarm config and secret names when changing their contents.

### What survives

Harness processes and profiles stay on the client machines. Clients reconnect and report live sessions and retained terminal output. On a leader change, browser and client sockets reconnect. A brief 503 or disconnect is possible. Timing depends on PostgreSQL, discovery, proxy checks and reconnects. Health checks establish availability, not uninterrupted delivery.

- Interactive starts, delegated starts and stops are journaled before acceptance. The same client process can recover unacknowledged commands using its instance ID and sequence number. A new process discards old commands. Terminal keystrokes and standalone one-shot prompts are never journaled. A crash between task reservation and command persistence may leave a launch interrupted. Check session and task status before repeating an interrupted request. The gateway does not replay mutations.
- Terminal output is limited to the client replay window. Drafts are browser-local. A pending notification may be delivered twice if failover occurs after delivery and before persistence.
- A partitioned old process may have in-flight work until it detects a failed database session. This design does not guarantee exactly-once external actions. Monitor database connections and avoid updates during critical launches.

## Check a release

Run `scripts/test-failover.sh IMAGE` with Docker, Go, Python 3 and curl. It uses disposable containers, an isolated Docker network and a local client. It checks state import, leadership, recovery after a forced kill, a start-first replacement and a post-failover command. It does not exercise Swarm scheduling or a database primary failover. In staging, repeat the update across real Swarm nodes and test the database failover path before relying on it.

References include [Swarm deployment settings](https://docs.docker.com/reference/compose-file/deploy/), [DNS round-robin discovery](https://docs.docker.com/engine/swarm/networking/) and [PostgreSQL advisory locks](https://www.postgresql.org/docs/current/explicit-locking.html#ADVISORY-LOCKS).

## Version compatibility and recovery

Run `scripts/test-failover.sh CANDIDATE_IMAGE PREVIOUS_IMAGE` to exercise an upgrade and rollback with a live client and the common task and history format. Supply local images including the previous release. The test also backs up the disposable PostgreSQL table and verifies the restore through a fresh isolated control plane.

A successful test of shared fields does not establish full backwards compatibility. In particular v0.4.0 cannot enforce paused workflows, multiple-choice restrictions, or retain newer history metadata if it rewrites records. Avoid using these features while old replicas can take leadership. Before a downgrade, pause client activity, settle the outbox and verify schema and policy compatibility. If the old version cannot interpret current state, restore a pre-upgrade backup to a separate database and account for all later work before switching traffic.

### PostgreSQL recovery drill

Use the intended database provider's backup procedure in production. For a logical drill against a dedicated database, use PostgreSQL connection profiles with the database name and permissions configured outside the shell command. Create an empty recovery database first. Keep the dump private because it contains task text and recorded decisions.

```sh
umask 077
pg_dump --format=custom --table=public.synaxis_state --file=synaxis.dump 'service=synaxis_source'
pg_restore --exit-on-error --no-owner --dbname='service=synaxis_recovery' synaxis.dump
```

Start a matching release against the restored database on an isolated network. Keep live clients and notification services disconnected. Verify operator access, retained history and task results before considering cutover. Profile files, provider conversations, recovery keys and client checkpoints require separate client-side backups. A restore drill is separate from database primary failover testing.
