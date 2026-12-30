# Synaxis roadmap

## Available for local testing

- Run the control plane with Compose or use the optional [Swarm deployment](deploy/HA.md). A standby takes over when the active server exits. The dashboard and workers reconnect.
- Launch isolated profiles, check Codex and Claude Code sign-in, switch between chat and terminal, inspect host usage, and adjust supported limits on running sessions.
- Continue successful Codex and Claude Code conversations from structured chat.
- Filter reported token and cost totals for completed structured Codex and Claude Code runs.
- Review history and notifications, supervise sessions, and coordinate staged work across clients with approvals.
- Install the dashboard as a PWA. Background notifications require a connected browser or a separately configured delivery service.

## Release validation

- [ ] Run a mixed-version upgrade and rollback across multiple Swarm hosts. Confirm session continuity, pending command recovery, and gateway availability during host loss.
- [ ] Test PostgreSQL failover and restore from backup with the intended database provider. Record recovery time and check for missing or repeated work.
- [ ] Verify published images and native archives on each target architecture. Exercise real provider CLIs with disposable profiles.
- [ ] Validate HTTPS installation and notification delivery on physical mobile devices.

## Further development

1. Add provider approval prompts to structured chat. Define transcript retention and opt-in encryption before adding durable replay and worker restart recovery.
2. Add profile lifecycle controls, Hermes status where supported, workspace selection, Git worktrees and pull request review.
3. Add workflow artifacts, recovery and retry controls, budgets, summary reports and configurable delegation policies.
4. Add service installation for macOS and Linux, harness update checks, administrative settings and audited key rotation.
5. Expand notification rules and delivery options, including closed-app push and Android packaging.
