# Synaxis

**Run OpenAI Codex, Claude Code and Nous Hermes across your machines from one dashboard.**

Start a coding session on your workstation, ask a second agent on a Linux server to review the commit, and answer a permission request from your phone. Self-host Synaxis on your network. Your tools, repositories and profiles stay on the machines where you use them.

[Get started](docs/start.md) · [User manual](docs/README.md) · [Download clients and Android APK](https://github.com/memphisx/synaxis/releases/latest) · [Roadmap](ROADMAP.md)

![Synaxis overview showing five active sessions, three connected machines and decisions waiting in the inbox, using sample data](docs/images/overview.png)

## From a single prompt to a reviewed change

- **Pick up a conversation.** Switch between [chat and a live terminal](docs/workspace/sessions.md) without restarting the agent. Watch a second session alongside it.
- **Bring your projects.** [Scan a folder](docs/workspace/projects.md) for existing harness configurations. Choose the repository, machine and profile for each role.
- **Give another agent the review.** [Hand off a commit](docs/automation/workflows.md#hand-off-a-committed-stage-for-independent-review) to a fresh Git worktree. Inspect the result before approving the next stage.
- **Know when to step in.** Track session CPU and memory alongside project spending. [Get notified](docs/operations/notifications.md) when a run exits or a project reaches its spending target.

## Try it on one machine

Run the dashboard with Docker. This starts on localhost and saves the account and history in a named volume.

```sh
docker run -d --pull=always --name synaxis -p 127.0.0.1:8080:8080 \
  -v synaxis-data:/data ghcr.io/memphisx/synaxis:latest
```

Open [Synaxis](http://127.0.0.1:8080), create your owner account and select **Clients → Pair a client**. [Install the matching macOS or Linux client](docs/start.md#2-install-the-client) on the host where your CLI runs. One client can manage all three tools.

[Docker Compose](docs/install/docker.md) · [Kubernetes](deploy/KUBERNETES.md) · [Connect another machine](docs/install/docker.md#connect-over-a-lan) · [Build from source](docs/development/build.md)
