[Manual](../docs/README.md#installation) / Installation

# Synaxis on Kubernetes

The [manifest](kubernetes.yaml) runs three interchangeable control planes behind one internal Service. Workers stay on the machines that run the harnesses. This example has passed schema validation. Live deployment and upgrade testing are pending.

The manifest is for fresh installations. Restrict access until the first operator creates an account in the dashboard. For an existing deployment keep the old admin configuration through account setup and follow the [cluster key transition](HA.md#dashboard-accounts-and-cluster-key-transition).

## Before deployment

- Check your kubectl context. Use a dedicated namespace and three schedulable hosts for resilience. The scheduler prefers separate hosts. Verify placement after deployment.
- Replace `REPLACE_WITH_COMPATIBLE_TAG` in your checkout of [deploy/kubernetes.yaml](kubernetes.yaml) with an image built from the shared schema implementation. The old v0.4.0 release is incompatible. Pin a digest for repeatable upgrades. For a private package, configure an image pull secret in the namespace and reference it in the pod template.
- Follow the [PostgreSQL requirements and migration instructions](HA.md). All pods need the same dedicated database, session-level connections and one writable primary. Back up existing state before migration. Complete the one-time import before starting any pod.
- Prepare two nonempty files outside the repository. Use a random cache encryption key in `cluster-key` and the PostgreSQL connection URL in `database`. Use unique random keys of at least 24 characters. Restrict Secret access to trusted administrators.

## Install

Run from the repository root.

```sh
kubectl config current-context
kubectl create namespace synaxis
kubectl -n synaxis create secret generic synaxis \
  --from-file=cluster-key=/secure/cluster-key \
  --from-file=database=/secure/database
kubectl -n synaxis apply --dry-run=server -f deploy/kubernetes.yaml
kubectl -n synaxis apply -f deploy/kubernetes.yaml
kubectl -n synaxis get pods -o wide
kubectl -n synaxis get endpointslices -l kubernetes.io/service-name=synaxis -o yaml
```

Expect three Ready pods. Each can accept browser and worker WebSockets. Use a stable address for clients and allow HTTP upgrades through your ingress. The Service alone is internal to the cluster.

## Migration and rollout

The old StatefulSet is incompatible with the shared schema. Stop all old replicas, back up the database and follow the [offline migration](HA.md#one-time-migration-from-the-previous-postgresql-format) before applying this Deployment. Remove the old StatefulSet and headless Service after verifying the backup. Applying the new manifest alone does not remove them.

For later releases using the same schema, update the Deployment and watch the rollout.

```sh
kubectl -n synaxis set image deployment/synaxis control-plane="${SYNAXIS_IMAGE:?Set an immutable compatible image}"
kubectl -n synaxis rollout status deployment/synaxis
kubectl -n synaxis get pods -o wide
```

Allow capacity for one extra pod. Verify an existing session receives input after its socket reconnects. Use `kubectl -n synaxis rollout undo deployment/synaxis` only if the previous Deployment revision supports the same data format. Protect the database and its backups separately.


## Register machines

Once all replicas support pairing, run the [client command](../docs/install/clients.md#pair-a-client) and approve the matching code in **Clients**. Any replica can handle approval. Existing installations using static registrations must retain their `SYNAXIS_CLIENTS_FILE` setting and mount when updating these examples. Use a new name for a new machine.
