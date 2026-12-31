[Manual](../docs/README.md#installation) / Installation

# Docker Swarm

For an existing Swarm cluster, first review [shared PostgreSQL requirements and migration](HA.md). For a single host use [Docker](../docs/install/docker.md).

## Swarm example

1. Provide capacity for three control planes and one overlapping replacement. The [stack](../docker-stack.yml) publishes the control plane directly. Spread workers across failure domains with the optional `zone` label. Check actual placement.
2. Prepare two private files outside this repository. The cluster-key file contains a random cache encryption key and the database file contains a PostgreSQL connection URL. Use unique random keys of 24 or more characters. Keep the same identities across replicas.
3. Run the following from the repository root on a manager. Choose an image tag or digest that includes the shared schema. Swarm stack deploy reads the exported shell environment.

```sh
docker secret create synaxis_cluster_key /secure/cluster-key
docker secret create synaxis_database /secure/database-url
export SYNAXIS_IMAGE="ghcr.io/memphisx/synaxis:${VERSION:?Set VERSION to the published tag}"
export SYNAXIS_PORT=8080
docker stack config -c docker-stack.yml >/dev/null
docker stack deploy --with-registry-auth -c docker-stack.yml synaxis
docker stack services synaxis
docker service ps synaxis_control-plane
```

The sample publishes HTTP on the Swarm ingress network. Restrict it to a trusted LAN or put TLS termination in front of both HTTP and WebSockets. Keep the service address stable for clients, browsers and MCP. Use a load balancer or failover address in front of multiple Swarm nodes if individual node loss must be tolerated.

Optional MCP and Pushover settings use environment values in this example, visible to Swarm managers. To mount them as secrets instead, replace each variable with its corresponding `_FILE` path and grant the control plane access to that secret. Never configure both sources.

## Rolling updates

For compatible updates, change the pinned image and deploy the stack again. The orchestrator replaces one task at a time. Existing sockets on a stopped server reconnect. The harness processes stay on worker machines. Verify all replicas are ready and check a session before proceeding.

## Register machines

Once all replicas support pairing, run the [client command](../docs/install/clients.md#pair-a-client) and approve the matching code in **Clients**. Any replica can handle approval. Existing installations using static registrations must retain their `SYNAXIS_CLIENTS_FILE` setting and mount when updating these examples. Use a new name for a new machine.
