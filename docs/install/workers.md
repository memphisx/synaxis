[Manual](../README.md#installation) / Installation

# Run a worker in Docker

Choose a worker for a dedicated environment with its own workspace. Keep the [native client](clients.md) on machines where Synaxis needs to use existing local CLI sessions or profiles.

| Dockerfile target | Contents |
| --- | --- |
| `client` | Synaxis, Git and process monitoring. Supports [API profiles](../workspace/api.md) without installing a provider CLI. |
| `worker` | Adds Node.js, Python, Codex, Claude Code and Hermes. Sign in to the providers you intend to use. |

## Start one worker

From a checkout, set the URL reachable **from the container**. The worker connects outbound. It needs no published ports or Docker socket.

```sh
export SYNAXIS_SERVER=http://control-plane.local:8080
export SYNAXIS_WORKER_NAME=builder-1
docker compose -p builder-1 -f docker-compose.worker.yml up -d --build
docker compose -p builder-1 -f docker-compose.worker.yml logs -f worker
```

Compare the pairing code in the log with **Clients → Pair a client**. Approve only the matching request. Open **Profiles** to sign in, then choose this client under **New session**. Use a private network or HTTPS. For unattended registration use the existing [static registration](clients.md#static-registration) with a separate client key file mounted read-only and `SYNAXIS_KEY_FILE` pointing to it.

The [Compose recipe](../../docker-compose.worker.yml) defaults to two CPUs, 2 GiB of memory and 512 processes. Adjust `SYNAXIS_WORKER_CPUS` and `SYNAXIS_WORKER_MEMORY` to suit the job. Docker enforces these limits across the container. Host readings inside a container may reflect the underlying system.

- The client runs as UID and GID 10001. Named volumes preserve pairing and profiles under `/home/synaxis/.synaxis` and project files under `/workspace`. Bind mounts must be accessible to that user.
- For another worker, use a different Compose project name and client name. Never share identity volumes or scale copies with the same name. Keep separate workspaces for concurrent edits.
- For a disposable workspace, replace the workspace volume with a writable temporary mount. Keep the identity volume unless you intend to pair again.
- To enable repository checkout, configure [Git sources](../workspace/git.md). Extend the image for compilers or project dependencies. Switch back to `USER 10001:10001` after installation.
- To upgrade, drain the worker in **Clients**, wait for sessions to finish, replace its image and resume launches. Keep the previous image for rollback. Manage the container through its image instead of installing a host service inside it.

## Use a prebuilt image

The separate **Publish worker images** Actions workflow requires manual dispatch on a stable release tag containing the workflow. It builds and checks each target on native Linux amd64 and arm64 runners before publishing the versioned indexes. This workflow does not run on a regular push. Confirm the requested version exists first.

Set `SYNAXIS_WORKER_IMAGE` to `ghcr.io/memphisx/synaxis-worker:<version>` or `ghcr.io/memphisx/synaxis-client:<version>` including the leading v. Replace `--build` with `--no-build --pull always` in the start command. For local builds of the smaller target, set both `SYNAXIS_WORKER_TARGET=client` and `SYNAXIS_WORKER_IMAGE=synaxis-client:local`.

## Mount API profiles

Create a [private JSON file](../workspace/api.md) outside the checkout. On Linux a bind mount preserves numeric ownership and permissions. Make the file readable only by UID 10001. Add a local Compose override such as `worker-api.yml` outside the repository.

```yaml
services:
  worker:
    environment:
      SYNAXIS_API_PROFILES: /run/synaxis/profiles.json
    volumes:
      - /absolute/private/path/profiles.json:/run/synaxis/profiles.json:ro
```

Add `-f /absolute/path/worker-api.yml` after the recipe filename in the Compose commands. Use a dedicated API worker when running untrusted projects. A process with the same OS user can read this mount.
