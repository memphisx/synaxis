[Manual](../README.md#development) / Development

# Build and test

Run the Go server, client and Quasar dashboard from a source checkout.

[Local trial](#local-trial) · [Build the Docker image locally](#build-the-docker-image-locally) · [Release checks](#release-checks)

## Local trial

Use macOS or Linux with Go 1.27.4 and Node 24 with npm. macOS clients and race tests require cgo and a C compiler. Linux release clients use the kernel PTY interface and build with cgo disabled. Run from the repository root. The web project maps the Etesian scope to GitHub Packages. Configure npm read access for npm.pkg.github.com in your user npm configuration if needed. Keep registry credentials outside this repository. See [web/package.json](../../web/package.json) for the pinned [Etesian Design](https://github.com/Etesian-design/design) dependencies.

```sh
(cd web && npm ci && npm run build)
go test ./...
go build -o synaxis .
./synaxis &
server_pid=$!
./synaxis -client desk
```

Open [the dashboard](http://127.0.0.1:8080), create your account and approve the client request. Stop the foreground client with Ctrl+C and the background server with `kill "$server_pid"` in the original shell.

## Build the Docker image locally

Use the [Compose configuration](../install/docker.md) in `.env` with `SYNAXIS_IMAGE=synaxis:local`. Export NODE_AUTH_TOKEN in your shell with read access to the Etesian npm packages on GitHub Packages. The override passes it as a BuildKit secret during dependency installation. Keep the token outside the project.

```sh
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build --wait
```

## Release checks

Run `go test -race ./...` and `CGO_ENABLED=0 go test -tags controlplane ./...`. The web tests use YAML and Vue. If the dashboard dependencies are already installed, skip the first three lines.

```sh
yaml_version=$(node -p "require('./web/package-lock.json').packages['node_modules/yaml'].version")
vue_version=$(node -p "require('./web/package-lock.json').packages['node_modules/vue'].version")
npm install --prefix . --ignore-scripts --no-save --no-audit --no-fund "yaml@$yaml_version" "vue@$vue_version"
node --test web/*.test.js
```

For a browser check, build the dashboard, run `npm ci --prefix tests/browser`, set `CHROME` to your local Chrome or Chromium executable and run `tests/browser/run.sh`. The script starts an isolated client with a fixture executable and a loopback server on port 29319. It exercises the operator UI, structured output, workflow creation, mobile navigation and the offline shell. Run with `SYNAXIS_TEST_REPLICAS=1` and Docker to split the dashboard WebSocket, client and API across three servers on ports 29319–29321. The release workflow runs both browser modes and the [failover test](../../deploy/HA.md).

## Service upgrade drills

Run these from the repository root. Each drill starts a disposable control plane, installs a test client, checks the replacement and rollback revisions, and exercises service restart. Both use a local build and a temporary home. Neither needs a provider account.

| Environment | Command | Isolation |
|---|---|---|
| macOS with a logged-in desktop user, Go and Python 3 | `scripts/test-launchd.sh` | A separate launchd label compiled into a temporary copy of the client |
| Docker with ARM64 container support and Go | `scripts/test-systemd.sh` | An Ubuntu 24.04 ARM64 virtual machine with a systemd user manager and loopback networking |

The Linux drill downloads Ubuntu packages during image construction. The guest runs under QEMU without a host service mount. To check the first upgrade from a published client, pass the path to its verified, extracted Linux ARM64 executable as the sole argument to `scripts/test-systemd.sh`. Only use a trusted executable. The drill uses the bootstrap option for older clients because it owns the idle test service.

A successful drill verifies the local install path and service manager. Checking published update discovery and downloads also requires two compatible releases.
