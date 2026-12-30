# Self-hosted release runners

Synaxis uses [GitHub self-hosted runner labels](https://docs.github.com/en/actions/how-tos/manage-runners/self-hosted-runners/use-in-a-workflow). Each row requires one matching runner available to this repository.

| Default labels | Jobs | Requirements |
| --- | --- | --- |
| self-hosted, linux, x64 | Tests, Linux AMD64 client, publication | Ubuntu 24.04, Docker Engine with Compose and Buildx, Node 24 with npm, Python 3, Chrome as google-chrome, GitHub CLI, curl and sha256sum |
| self-hosted, linux, ARM64 | Linux ARM64 client | Ubuntu 24.04 ARM64 |
| self-hosted, macOS, ARM64 | Both Mac clients | Apple Silicon, current Xcode command line tools with clang, both target architectures and lipo |

All machines need Git, tar, a C toolchain for cgo and access to download the Go version specified by go.mod. The Mac runs native tests, cross-compiles the Intel client and checks both archives with lipo.

Use the repository's **Settings → Actions → Runners → New self-hosted runner** instructions for the newest runner package offered to this repository. Keep automatic updates enabled and retain default labels. The workflow selects machines by platform and architecture. Runner software updates happen on the machines.

This repository is public. Use dedicated, disposable machines with clean workspaces, isolated Docker daemons and no access to production networks or credentials. Keep the release runner separate from the production Swarm. Protect main and release tags. Fork pull requests are excluded from this workflow. Review [GitHub's self-hosted runner security guidance](https://docs.github.com/en/actions/reference/security/secure-use#hardening-for-self-hosted-runners) before registering machines.

Check availability before a release.

```sh
gh api repos/memphisx/synaxis/actions/runners --paginate \
  --jq '.runners[] | [.name, .status, (.labels | map(.name) | join(","))] | @tsv'
```

Missing or offline runners leave matching jobs queued. There is no GitHub-hosted fallback.
