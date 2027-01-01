[Synaxis](../README.md) / Documentation

# Synaxis manual

**[Run your first session](start.md)** takes you from a single Docker container to a conversation with an agent. If you already have a server, [pair a machine](install/clients.md#pair-a-client) or [connect a phone](install/mobile.md).

## How Synaxis works

The **control plane** serves the dashboard, manages access and coordinates work. A **client** runs on each macOS or Linux machine and connects out to the server. The client starts the installed **harness** (Codex, Claude Code or Hermes) with a selected **profile** and working directory.

A **session** is a run on a client. A **project** groups folders, team roles, notes and a spending target. A **workflow** assigns tasks in stages. You can run sessions without creating projects or workflows.

## Installation

| I want to… | Guide |
| --- | --- |
| Run one server on my network | [Docker and Compose](install/docker.md) |
| Deploy a replicated service | [Kubernetes](../deploy/KUBERNETES.md) · [PostgreSQL and failover](../deploy/HA.md) |
| Set up access for my team | [Owner, reviewers, viewers and API keys](install/accounts.md) |
| Connect a workstation or start its client at login | [Client installation and pairing](install/clients.md) |
| Run a dedicated client with Docker | [Worker images and Compose](install/workers.md) |
| Upgrade a running service, rebuild locally or roll back | [Client updates](install/updates.md) |
| Use Synaxis on my phone | [Android APK and web app](install/mobile.md) |

For an existing Swarm cluster, see the [optional stack recipe](../deploy/SWARM.md).

## Everyday use

- [Dashboard and inbox](workspace/dashboard.md) — find active work and answer requests.
- [Native API chat](workspace/api.md) — configure models, approve file sharing and track usage.
- [Profiles and sign-in](workspace/profiles.md) — authenticate remotely or link an existing account.
- [Sessions](workspace/sessions.md) — start a run, use chat and terminal, or watch two sessions together.
- [Reviewing work in chat](workspace/review.md) — attach files, compare changes and restore saved versions.
- [Structured chat](workspace/structured.md) — inspect tool events, review permissions and fork a conversation.
- [Resume a conversation](workspace/resume.md) — find Codex threads, attach to supported sessions and recover snapshots.
- [Workspaces and Git](workspace/git.md) — browse folders, inspect changes and create worktrees.
- [Projects and teams](workspace/projects.md) — import repositories, prepare roles and set spending targets.

## Automation

Start with a [project brief](workspace/projects.md#manage-projects-and-teams). Give one agent the implementation and another the review. Use a [committed handoff](automation/workflows.md#hand-off-a-committed-stage-for-independent-review) when the reviewer needs an exact revision.

- [Delegations and MCP](automation/delegations.md) — let agents request help or ask you a question.
- [Factory workflows](automation/workflows.md) — plan dependencies, approve stages and retry interrupted work.
- [Schedules and webhooks](automation/scheduling.md) — run a recurring task or trigger a plan from another service.
- [Activity and supervision](automation/supervision.md) — detect quiet sessions and arrange an independent review.

## Operations

- [Resources and capacity](operations/resources.md) — CPU, memory, runtime and spending limits.
- [Notifications](operations/notifications.md) — browser preferences, Pushover and HTTPS webhooks.
- [History and analytics](operations/history.md) — retained runs, usage, estimates and exports.
- [Owner single sign-on](operations/sso.md) — configure an optional OpenID Connect identity.
- [Storage and upgrades](operations/maintenance.md) — backups, compatibility and reconnect behavior.
- [Troubleshooting](operations/troubleshooting.md) — diagnose connection, profile, workspace and delivery issues.

## Development

[Build and test](development/build.md) · [Publish releases](development/releases.md) · [Design studies](design/README.md) · [Roadmap](../ROADMAP.md)

The manual tracks the main branch. For an older installation, select its tag in GitHub before reading the guides. Commands that reference repository files assume you are in the repository root.
