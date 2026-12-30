# Portainer Swarm pilot

Use a separate stack, a dedicated empty PostgreSQL database, disposable client identities and an isolated LAN port. The pilot checks scheduling, networking and update behavior without sharing production state. See [HA prerequisites](HA.md) and [Portainer stack creation](https://docs.portainer.io/user/docker/stacks/add).

## Prepare

1. Choose the Swarm environment in Portainer. Ensure workers can pull the GHCR image. Configure registry access for a private package.
2. Create a Swarm **Config** named `synaxis_pilot_routing_v1` from the contents of [haproxy.cfg](haproxy.cfg).
3. Create three **Secrets** with the following names. Keep real values out of version control and the stack editor.

| Secret | Contents |
| --- | --- |
| synaxis_pilot_admin | A fresh operator key of at least 24 characters |
| synaxis_pilot_clients | A comma-separated list such as `pilotdesk=<unique client key>` |
| synaxis_pilot_database | PostgreSQL connection URL for the dedicated database |

The config and secret names are configurable via SYNAXIS_ROUTING, SYNAXIS_ADMIN_SECRET, SYNAXIS_CLIENTS_SECRET and SYNAXIS_DATABASE_SECRET. Leave optional notification delivery and MCP integration disabled for the first connectivity test. Enable MCP with separate test credentials before testing Factory.

## Deploy and validate

1. Under **Stacks**, create `synaxis-pilot` using the Web editor and paste [portainer-stack.yml](portainer-stack.yml). The file uses the external Swarm config so the editor needs no repository checkout.
2. Set `SYNAXIS_IMAGE` to an immutable published image tag or digest. The published baseline `ghcr.io/memphisx/synaxis:v0.4.0` supports HA. Use a newly published image for new features. Choose a free `SYNAXIS_PORT` if the default pilot port 18080 is in use.
3. Deploy and inspect both services. Expect two control-plane tasks and two gateways. Check node placement and confirm one active writer in service logs.
4. On the trusted network, check `http://SWARM-HOST:18080/readyz` and open the dashboard. Start a disposable client with the matching key and a stable gateway address. Leave remote shell disabled unless required.
5. Start a test session and note its ID. Update the image in Portainer. Monitor tasks, brief reconnects, history and the session ID. Send another message after the upgrade. Avoid enabling new features until the previous image can no longer become active.
6. In a separate exercise, test failure of a pilot task and recovery of the client connection. Record outage duration and any lost work. Do not drain a shared production node for this check.

## Rollback and cleanup

See [version compatibility and recovery](HA.md). Retain the previous immutable image and a backup taken before upgrading. Removing the pilot stack leaves external secrets, config and the dedicated database in place. Review these resources separately after testing.

Regenerate the editor file from the repository root with `scripts/portainer-stack.sh > deploy/portainer-stack.yml`. CI verifies it matches the generator.
