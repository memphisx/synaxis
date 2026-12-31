[Manual](../README.md#installation) / Installation

# Docker and Compose

Run one control plane with persistent local storage. The native client runs on each machine that hosts your tools.

[Single container](#single-container) · [Docker Compose](#docker-compose) · [Connect over a LAN](#connect-over-a-lan) · [Install the web app over HTTPS](#install-the-web-app-over-https) · [Stop and upgrade](#stop-and-upgrade)

## Single container

Follow the [one-machine quick start](../start.md). The published image includes the web app. The quick start uses the volume `synaxis-data`. Compose creates a separate volume by default. Switching recipes without reusing the original volume opens an empty installation.

## Docker Compose

The image contains the control plane and the built dashboard. Run clients directly on each host with its own CLI installations. The container runs as UID 65532 with a read-only filesystem. Compose mounts a named volume for session history at `/data`. The rest of the container filesystem is read-only. No Docker socket is needed.

From a checkout containing [docker-compose.yml](../../docker-compose.yml), create a new `.env` once. Use the same release for the image and client.

```sh
(
  set -euC
  umask 077
  {
    echo 'SYNAXIS_IMAGE=ghcr.io/memphisx/synaxis:v0.16.0'
    echo 'SYNAXIS_BIND=127.0.0.1'
    echo 'SYNAXIS_PORT=8080'
  } > .env
)
```

For a private image, first run `docker login ghcr.io` with package read access.

```sh
docker compose pull
docker compose up -d --wait
docker compose ps
```

Open [the dashboard](http://127.0.0.1:8080), [create your account](accounts.md) and [pair your first client](clients.md#pair-a-client).

## Connect over a LAN

Create the owner account on localhost first. For Compose, set `SYNAXIS_BIND` in `.env` to the server’s LAN IPv4 address and run `docker compose up -d --wait`. For the single container, stop and remove the container, then repeat the quick start with that address in place of `127.0.0.1`. Keep the same named volume and image version.

On each machine, use the LAN address in the [pairing command](clients.md#pair-a-client). HTTP exposes passwords, client credentials and terminal traffic in transit. Restrict access to trusted devices and use HTTPS across untrusted networks.

## Install the web app over HTTPS

The default Compose file supports HTTP on a trusted network. To use the installable app on another device, provide a trusted certificate and key in a dedicated directory outside this repository named `fullchain.pem` and `privkey.pem`. Set `SYNAXIS_HOST` to a hostname covered by the certificate and resolvable on your LAN. Set `SYNAXIS_CERT_DIR` to the absolute directory path and `SYNAXIS_BIND` to the server LAN address.

```sh
docker compose -f docker-compose.yml -f docker-compose.https.yml up -d
```

This override removes the direct HTTP port and proxies the UI, API and WebSockets through Caddy. Point clients and MCP connections at the HTTPS URL. For a private CA, install its trust certificate on each machine and phone. Set `SYNAXIS_HTTPS_PORT` if 443 is unavailable.

Open the [mobile guide](mobile.md) to install the web app or APK.

## Stop and upgrade

Run `docker compose down` to stop Compose. Preserve the history volume. To upgrade, change the image tag, pull and start the service again. [Check client compatibility and storage](../operations/maintenance.md) before upgrading.
