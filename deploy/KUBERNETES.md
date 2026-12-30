# Synaxis on Kubernetes

The [manifest](kubernetes.yaml) runs two control planes behind one internal Service. Workers stay on the machines that run the harnesses. This example has passed schema validation. Live deployment and upgrade testing are pending.

## Before deployment

- Check your kubectl context. Use a dedicated namespace and two schedulable hosts for resilience. The scheduler prefers separate hosts. Verify placement after deployment.
- Choose a published GHCR image with PostgreSQL support. Check the example tag before applying and pin a digest for repeatable upgrades. For a private package, configure an image pull secret in the namespace and reference it in the pod template.
- Follow the [PostgreSQL requirements and migration instructions](HA.md). Both pods need the same dedicated database, session-level connections and one writable primary. Back up existing state before migration. Complete the one-time import before starting either pod.
- Prepare three nonempty files outside the repository. Use an operator key in `admin`, comma-separated pairs such as `desk=<key>,lab=<key>` in `clients`, and the PostgreSQL connection URL in `database`. Use unique random keys of at least 24 characters. Restrict Secret access to trusted administrators.

## Install

Run from the repository root.

```sh
kubectl config current-context
kubectl create namespace synaxis
kubectl -n synaxis create secret generic synaxis \
  --from-file=admin=/secure/admin \
  --from-file=clients=/secure/clients \
  --from-file=database=/secure/database
kubectl -n synaxis apply --dry-run=server -f deploy/kubernetes.yaml
kubectl -n synaxis apply -f deploy/kubernetes.yaml
kubectl -n synaxis get pods -o wide
kubectl -n synaxis get endpointslices -l kubernetes.io/service-name=synaxis -o yaml
```

**Expected steady state is one Ready pod and one Running standby showing 0/1.** Both pass /livez. Only the PostgreSQL lock holder passes /readyz and receives traffic through the synaxis Service. Check the EndpointSlice conditions for exactly one ready address. If neither becomes ready, check pod events, logs, database connectivity and lock ownership. If both become ready, stop routing traffic and verify the shared database configuration.

For local inspection, substitute the Ready pod name below. A port-forward targets that specific pod and ends when it exits.

```sh
kubectl -n synaxis port-forward pod/synaxis-0 8080:8080
# In another terminal
curl -fsS http://127.0.0.1:8080/readyz
```

For LAN clients, route a private load balancer or internal Ingress to Service **synaxis** on port 8080. Preserve the root path, allow WebSocket upgrades and configure long-lived connections. Use TLS for operator and client traffic. Keep the headless synaxis-pods Service internal. Do not expose individual pod addresses to clients.

## Upgrade and rollback

The [StatefulSet](https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/) uses Parallel startup and OnDelete updates. A conventional ordered rollout can wait indefinitely for the standby's [readiness probe](https://kubernetes.io/docs/concepts/configuration/liveness-readiness-startup-probes/). Generic rollout status and checks requiring two Ready replicas are unsuitable here.

1. Back up PostgreSQL, record the old image digest and verify both releases can share the database schema. Edit the image in the manifest and apply again. Existing pods continue running.
2. Identify the standby with the commands below. Confirm both pods are Running and started, and verify the active endpoint before proceeding.
3. Delete **only the standby**. Wait for its replacement to start with the new image. Verify /livez, stable restart counts, database connectivity and continued availability of the original active pod. Stop here if any check fails.
4. Recheck roles. Delete the old active pod only when its upgraded peer is healthy. Expect a brief reconnect while leadership changes. Wait for exactly one ready endpoint and two started pods on the new image. Verify the dashboard, worker reconnections and a running session.
5. To roll back, restore the previous compatible image and repeat the same sequence for changed pods. A database migration may need a separate recovery plan. Never force-delete both pods.

```sh
kubectl -n synaxis get pods -o custom-columns='NAME:.metadata.name,STARTED:.status.containerStatuses[0].started,READY:.status.containerStatuses[0].ready,RESTARTS:.status.containerStatuses[0].restartCount,IMAGE:.status.containerStatuses[0].image'
# Set POD to the single verified target for this step
kubectl -n synaxis delete pod "${POD:?Choose one verified pod}"
kubectl -n synaxis get pods -w
```

Use the same controlled replacement process after changing Secret contents. The server reads those files at startup.
