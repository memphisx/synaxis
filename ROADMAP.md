# Synaxis roadmap

## Available for local testing

- Run the control plane with Compose or use the optional [Swarm deployment](deploy/HA.md). All PostgreSQL-backed replicas accept traffic. The dashboard and workers reconnect.
- Launch isolated profiles, check Codex, Claude Code and Hermes sign-in, switch between chat and terminal, inspect host usage, and adjust supported limits on running sessions.
- Continue successful Codex, Claude Code and Hermes conversations from structured chat.
- Filter reported token and cost totals for completed structured Codex, Claude Code and Hermes runs.
- Review history and notifications, supervise sessions, and coordinate staged work across clients with approvals.
- Install the dashboard as a PWA. Configure Web Push for alerts while the dashboard is closed. Android also supports scheduled checks for session problems over HTTPS.

## Container workers and native APIs

- [x] [Container workers](docs/install/workers.md) with persistent pairing and profiles, Compose resource limits, a CLI bundle and a manual multi-architecture publication workflow.
- [x] [Worker-hosted API chat](docs/workspace/api.md) with private profiles, streaming, bounded context, encrypted recovery, usage estimates, approved workspace reads and delegated runs.
- [ ] Publish and validate both images on each target architecture, including fresh pairing, provider sign-in and an upgrade with retained volumes.
- [ ] Check provider compatibility and mixed CLI/API workflows with real accounts, including file approvals, token totals and cost estimates.
- [x] [Approved native edits and tests](docs/workspace/api.md#approve-edits-and-tests) with client-defined files and named commands, a diff before approval and stale-file checks.

## Conversation workspace

- [x] [Conversation search, branch navigation, reviewed cross-client text handoff and parallel reply comparison](docs/workspace/review.md#find-and-compare-conversations). Native branch points depend on the provider. Provider session files stay on the source client.
- [x] [Structured chat](docs/workspace/structured.md) with slash commands, model selection, activity, plans, context usage, quota windows and cost coverage when reported.
- [x] Multi-file context, opt-in encrypted attachment history and drafts and paused queue recovery.
- [x] Search tracked text, review unified or split diffs, comment on lines and restore reviewed files or hunks from manual or automatic checkpoints.
- [x] Preview documents, generated images, diagrams and charts. Run trusted HTML interactively only after explicit confirmation.
- [x] Verify local branch behavior with installed Codex and Claude Code against isolated providers. Exercise Hermes ACP branching with protocol fixtures.
- [x] Verify the published v0.20.0 APK certificate against the pinned fingerprint and all five download checksums. This release predates the signed update manifest.

## Release validation

- [x] Verified the v0.17.0 and v0.18.0 archive and APK checksums and matched both APK signatures to the pinned release certificate. Ran both Linux images and clients on arm64 and amd64, and both macOS arm64 clients. Inspected the macOS Intel binaries without executing them.
- [x] Ran [service upgrade drills](docs/development/build.md#service-upgrade-drills) with separate launchd and systemd user services. Tested a detached launchd updater and a Linux ARM64 upgrade from the published v0.18.0 client to a fixture build. Both service managers restarted and rolled back. Legacy rollback confirmed process startup only.

- [x] Rehearsed a rolling upgrade from v0.17.0 to 4d8ec3d, rollback and re-upgrade across three containers on one host. Promoting the PostgreSQL standby restored the original session on all replicas in three seconds. Verified a restored backup separately. Eight sessions and two viewers delivered 2,975 batches in one minute at 28.1 ms p95.
- [x] Built all four native archives at 25a9809. Executed macOS arm64 and both Linux architectures, inspected the Intel Mac binary, and checked APK packaging. In a disposable service fixture, rebuilt the client, restarted it, checked reconnect and rollback, and forced a reconnect failure to verify automatic restoration. The fixture simulated the service manager.
- [x] Tested phone sign-in with two isolated Chromium sessions over local HTTPS, single redemption across PostgreSQL replicas, and authenticator challenges. Audited 350 synthetic dashboard captures in both themes.

- [x] Repeated the single-host upgrade, rollback and re-upgrade between v0.17.0 and bf535fa with a command pending. Three replicas served the original session within three seconds of PostgreSQL promotion. Verified task and history recovery, command delivery and a separate restore. Eight sessions delivered 2,959 batches to two viewers in one minute at 29.5 ms p95 latency.
- [x] Built four client archives at bf535fa. Verified the revision by running macOS arm64 and Linux arm64 and amd64. Inspected the Intel Mac executable and dynamic dependencies. An Intel Mac or compatible translation environment is still needed to run it.

- [x] On one Docker host, upgraded three replicas from v0.17.0 to 5355d2c, rolled back and upgraded again with a pending command. All replicas served the original session within four seconds of PostgreSQL standby promotion. Verified command delivery, task and history recovery and a separate backup restore. The two-minute load check delivered 6,874 batches across eight sessions to two viewers at 22.9 ms p95 latency.

- [x] Tested 2608551 on one Docker host. Eight sessions delivered 32,659 batches to two viewers in ten minutes with 23.6 ms p95 latency. Rolled three replicas back to v0.15.0 and forward again. All three served the original session three seconds after PostgreSQL standby promotion. Verified a separate backup restore, recovered tasks and history, and issued a command after failover.

- [x] Single-host endurance drill on e24dbf2 with eight sessions and two viewers. Delivered 32,455 batches in ten minutes at 24.5 ms p95 latency. Rolled three replicas back to v0.12.0 and forward again. Standby promotion recovered the session in three seconds. Verified the backup through a separate control plane.

- [x] Rehearsed a local three-replica upgrade from v0.11.0, rollback and re-upgrade with a pending command. Separate disposable PostgreSQL promotion restored the original session on every replica in two seconds. The one-minute terminal load test delivered 3,273 batches across eight sessions to two viewers with 25.5 ms p95 latency. These measurements describe a single local Docker host.
- [x] Verified the v0.12.0 through v0.15.0 release checksums for all four native archives and the APK, and checked the APK signature with the Android SDK.

- [x] Local three-replica Docker test with a worker reconnect, concurrent dispatch and duplicate suppression. Restored a PostgreSQL dump to a separate database and verified tasks and history via the API.

- [x] Local Docker API rehearsal from v0.8.0 through upgrade, rollback and re-upgrade with a running worker session and pending command.
- [ ] Run a mixed-version upgrade and rollback across multiple Swarm hosts. Confirm session continuity, pending command recovery, and service availability during host loss.
- [ ] Test PostgreSQL failover and restore from backup with the intended database provider. Record recovery time and check for missing or repeated work.
- [ ] Verify published images and native archives on each target architecture. Exercise real provider CLIs with disposable profiles.
- [ ] Validate HTTPS installation and notification delivery on physical mobile devices.

## Product goal

An operator assigns a feature, reviews an agent-generated plan and approves the work. Synaxis coordinates implementation across isolated workspaces, tests and independent review. The operator can inspect each terminal, respond to questions, pause work and approve a pull request from desktop or phone.

## Control plane work supporting the product goal

Keep the delivery plan below in scope throughout the migration. The acceptance test is a real operator flow: create a project, assign a session from a different replica, review its output, replace a server during the run and continue the same session without repeating work.

- [x] Replace process leadership with transactional PostgreSQL records for clients, sessions, commands, tasks and projects. Migrate legacy rows transactionally during an offline upgrade.
- [x] Deliver changes across replicas, recover from missed notifications and prevent stale connections from taking over. Exercise concurrent queueing, acknowledgements and workflow advancement.
- [x] Claim notification work transactionally. Keep external requests outside transactions.
- [x] Route directly through native services and exercise three simultaneous replicas, loss of the connected replica and database restore.
- [ ] Rehearse an offline cutover and rollback using a copy of real data.
- [x] Local PostgreSQL 17 standby promotion with an active session, pending command and subsequent restore. All three APIs recovered in 3 seconds in one disposable Docker rehearsal.
- [x] Local three-replica terminal load check for 60 seconds. Two viewers received 3,576 verified batches across eight sessions at 1.86 MiB/s input and 21.94 ms p95 batch latency. See [test scope](deploy/HA.md#standby-promotion-and-load-checks).
- [ ] Repeat the drills under production network conditions and with the intended database provider.

After the replica checks, continue the harness, workspace and collaboration work below. Carry cross-replica tests into each milestone.

## Delivery plan

Group related milestones into releases when they are ready. Keep Go clients, the Go control plane, Quasar, Vue and Etesian Design. Preserve both Chat and Terminal. Test HA, permissions, compatibility with older clients and mobile layouts as features land. Each group below is open until its workflow works end to end.

### Harness experience
- [x] Hermes structured chat, resumption, streaming tool activity and reported usage with fixture tests.
- [x] Read model hints and effort options from CLI help and offer recent successful models per profile.
- [x] Discover visible Codex models for a checked profile through App Server.
- [x] Discover Claude Code model choices through an isolated control-protocol initialization on supported CLIs. Fall back to advertised help options on older versions.
- [x] Search retained chat, export matching messages, copy messages and code, reuse drafts and edit prompts as new runs.
- [x] Preview and insert small local UTF-8 files in structured prompts and follow-ups.
- [x] Stream Claude text when supported, show Claude edit and write proposals and render Codex file events and provided diffs.
- [x] Confirm and rerun the last available structured prompt as an independent session.
- [x] Stream Codex partial answers, provider summaries and reported context usage through App Server.
- [x] Route Codex command and patch approval requests to the operator.
- [x] Attach images to new and resumed Codex App Server turns on web and Android.
- [x] Native images on new and resumed Claude Code runs when the CLI advertises structured input.
- [x] Checked Hermes v1.1.2 in a disposable container. Structured image input is rejected by the gateway. Verified structured text and follow-up using a local fixture provider.
- [x] Central review of MCP questions, multiple-choice answers, proposals, results and operator decisions.
- [x] Opt-in Claude Code permission cards, single-use decisions, notification and limited decision history, verified with a fixture.
- [x] Resume a retained Hermes structured turn in the interactive terminal for provider questions and approvals without repeating the user prompt.
- [x] Opt-in Hermes ACP chat with form answers, one-time decisions and explicit resume by session ID.
- [ ] Validate interactive Hermes chat with an ACP-enabled installation and live provider hooks.

### Profiles and workspaces
- [x] List Claude Code sessions by profile and select eligible attach and resume IDs.
- [x] Show provider verification status after sign-in and let the owner retry failed authorization from the same dialog.
- [x] Link existing or default provider directories with a client-local grant.
- [x] Show loaded Codex threads from linked and managed shared daemons in Sessions with live state and resume preparation.
- [x] Open Codex and Claude native pickers, resume by UUID, and attach supported Claude background sessions.
- [x] Discover running local clients, list sessions and choose per-harness CLI profile defaults in the control plane.
- [x] Launch, detach and reattach interactive sessions from a local terminal while the dashboard remains connected.
- [ ] Validate provider session browsers and background attachment against live accounts on macOS and Linux.
- [x] Create, rename, archive and restore client-local profiles.
- [x] Client-local profile descriptions, colours, model and effort preferences and resource defaults for manual launches.
- [x] Permanent removal of archived profiles with typed confirmation.
- [x] Select [client-defined launch presets](docs/workspace/profiles.md#launch-presets) for managed profiles. Allowlisted environment settings work across all three providers. Codex and Claude Code also support local stdio MCP executables.
- [x] Guided provider setup and opt-in sign-in status monitoring for managed profiles. Hermes expiry warnings depend on the provider reporting an expiry time.
- [x] Opt-in directory browsing, Git project markers and per-client browser bookmarks.
- [x] Optional client-enforced launch directory restrictions for sessions, continuations and delegated work.
- [x] Recent client workspaces and project roles with profile bindings, goals and instructions in New session.
- [x] Inspect local Git branches, status, tracked diffs and recent history. Create worktrees from a reviewed commit, reopen existing checkouts and flag unresolved merge conflicts.
- [x] Import missing handoff commits on demand from explicitly mapped local or mounted repositories.
- [x] Create independent local repository clones on a new branch at the reviewed commit.
- [x] GitHub comparison links for published commits and a local draft with a handoff to the pull request form.
- [x] Start an isolated branch from a selected local branch tip with stale revision checks.
- [x] Clone public HTTPS repositories approved on each client into new workspace folders.
- [x] Opt-in public GitHub pull request status, file patches and review previews. Submit decisions on GitHub.

### Durable conversations
- [x] Owner-only retrieval of full encrypted structured turns and earlier linked messages from online clients, including read-only access through History.
- [x] Opt-in encrypted chat snapshots in browser storage with manual redaction, expiry, export, deletion and line search.
- [x] Optional encrypted structured output, provider ID, parent and last decision recovery on managed clients.
- [x] Extended encrypted local transcripts with prompt and decision history, selectable export and larger live structured replay windows.
- [x] Optional browser-side recording of interactive terminal output with bounded asciicast export.
- [x] Shared titles, tags, pins and archiving in session history.
- [x] Optional encrypted client recovery for completed structured turns across restarts.
- [x] Cross-client session groups with filtering and scoped usage totals.
- [x] Duplicate prompts and fork retained structured chat through a selected reply into a reviewed new session.
- [x] Recover selected conversation text into a new session from a saved browser snapshot, including on another client.
- [x] Restore interrupted managed Codex and Claude Code continuation links after the provider supplies a thread ID. Never replay a prompt automatically.
- [x] Client-enforced per-run timeouts and graceful stop with automatic escalation.
- [x] Persistent one-time scheduled launches, availability checks, cancellation and operator review.
- [x] Configurable age and count limits for encrypted recovery checkpoints.

### Fleet
- [x] Server-managed rolling updates with a shared concurrency limit and saved progress.
- [x] Client-approved provider upgrades with version refresh and launch exclusion.
- [x] Optional Ed25519 publisher verification for release updates.
- [x] [Sign and verify release manifests](docs/development/releases.md#sign-release-manifests) in CI and include the manifest and signature in release assets.
- [ ] Configure publisher keys, confirm the first signed release and distribute the public key independently.
- [x] Retain host peaks for 24 hours and alert on sustained CPU, memory and GPU pressure with the dashboard closed.
- [x] Generate, install, inspect and remove systemd user services and launchd agents.
- [x] Compare client and connected replica build revisions and show the harness capability matrix.
- [x] Owner-approved client pairing with matching codes, saved credentials, cross-replica reconnects and revocation.
- [x] Check the WebSocket protocol version before exchanging reports or commands and support legacy unversioned clients.
- [x] [Client updates](docs/install/updates.md) from published archives, trusted local binaries and source builds, with drain, reconnect checks, rollback, opt-in fleet batches and maintenance windows.
- [ ] Check login and logout on disposable provider accounts. Verify a published upgrade between two updater-enabled releases under native launchd and systemd user services.
- [x] Aggregate network rates and recent CPU and memory charts with accessible sample tables.
- [x] Client groups, capability lists and client-enforced maintenance windows.
- [x] Host load averages and uptime, Linux DRM GPU utilization and VRAM counters where supported.
- [x] Download client diagnostics with allowlisted platform, resource and version fields.
- [x] Opt-in persistent one-hour client CPU and RAM history across dashboard and worker restarts.
- [x] Linux NVIDIA utilization and VRAM with mixed DRM device support.
- [ ] Validate readings on physical NVIDIA and mixed-GPU Linux hosts.
- [x] Local client preflight with `synaxis doctor` for harness versions, presets, workspace configuration, broker connectivity and CLI defaults.
- [x] Guide owners through local CLI installation and upgrades from Clients, with per-machine detection, provider instructions and version checks.
- [x] Check provider-specific structured chat and resume flags in temporary profiles with `synaxis doctor`.
- [ ] Verify provider upgrades against live installations.
- [x] Select and remove multiple client-approved MCP servers independently of launch environment presets.
- [x] Persistent per-client concurrency limits, capacity-aware supervisor dispatch and client drain and resume controls.
- [x] Per-profile concurrency limits for manual, scheduled and supervised launches.
- [x] Queue priorities and optional deadlines for scheduled dispatch.
- [x] Optional CPU and available memory thresholds for scheduled dispatch.
- [x] Optional host and per-profile admission budgets on known retained usage.
- [x] Rank available clients within the same group for operator-confirmed placement of new sessions.
- [x] Dispatch unattended runs to the first eligible reporting client within an explicit list of up to eight machines.

### Collaboration
- [x] Discover participating clients, task harnesses and availability across replicas with MCP list_agents.
- [x] Scoped progress messages and operator replies for claimed tasks, with sender and time retained on the board.
- [x] Let claimants request operator-approved peer review or assistance, ask for decisions and share attributed text artifacts.
- [x] Version project goals, repository references and shared instructions. Preview and restore into a draft.
- [x] Link published results and Git handovers to project note revisions.

### Supervision
- [x] Opt-in supervisor triggers for quiet alerts and outstanding tool permissions, with a per-review runtime limit.
- [x] Detect structured provider errors, repeated failures, sign-in issues, rate limits and exhaustion. Suggest next steps and optionally trigger a bounded review.
- [x] Optionally suppress quiet alerts and supervisor triggers while CPU activity exceeds a configured threshold.
- [x] Highlight possible confirmation prompts after the configured quiet interval without sending keystrokes.
- [x] Classify model access, provider overload, connection failures and turn limits. Distinguish idle output from CPU activity and possible confirmation prompts.
- [x] Choose a backup supervisor and grace period for queued reviews. Enforce admission budgets, preserve the selected destination and block recursive supervision.
- [x] Offer one owner-confirmed retry for a failed review on the same destination and retain its previous attempt.
- [x] Suggest interventions from normalized triggers and live state, record the supervisor lifecycle and route operators to the source, profile or approval. One-shot reviews and one owner-confirmed retry bound each watch.

### Software factory
- [x] Discover projects on paired clients, preview repository metadata and review agent-drafted descriptions.
- [x] Open running conversations by workspace and explain blocked project roles before launch.
- [x] Review committed stage changes separately from uncommitted edits.
- [x] Optional commit handoff from a reviewed stage to an isolated downstream worktree, including revision and cleanliness checks at launch.
- [x] Persistent projects with goals, repository reference, team roles, instructions, workflow links and budget targets.
- [x] Versioned project notes, explicit stage snapshots and a workflow decision timeline.
- [x] Optional project spending gate at approval, claim and dashboard task launch based on retained costs.
- [x] Import and download small versioned plain text artifacts and save published results to notes.
- [x] Owner-only binary project files with download, confirmed deletion and shared PostgreSQL storage.
- [x] Pause and resume new assignments or cancel remaining work while preserving active runs.
- [x] Visual workflow map with parallel stage groups, drag-and-drop task swaps and client assignment.
- [x] Custom task dependencies, independent branch approvals, downstream rejection and YAML round trips.
- [x] Opt-in bounded rate-limit retries for eligible scheduled runs.
- [x] Append approval-gated follow-up stages without modifying existing tasks.
- [x] Commit conditions, manual stage retries with prior attempts, editable handoff summaries and stage approval checkpoints.
- [x] Expand a finite workflow repetition in the editor with explicit synchronization across branches.
- [x] Opt-in single retry for a confirmed workflow rate-limit exit with bounded backoff and admission checks.
- [x] YAML plan import and export, duplication, reordering and built-in templates for development, review, maintenance and release preparation.
- [x] Bounded recurring schedules with missed-run expiry and series cancellation.
- [x] Authenticated workflow webhooks with fixed templates, retained event deduplication and operator approval.
- [x] Live operations view with parallel stages, owners, blockers, results, decisions, observed runtime and reported usage for linked sessions.
- [x] Preserve previous attempts across retries, link retained sessions and include prior usage in project and workflow totals.
- [x] Add workflow summaries and error diagnostics beyond session status.

### Notifications and intelligence
- [x] Browser quiet hours with overnight schedules and an optional tool permission exception.
- [x] Separate dashboard and browser background routes for six event types with links to the relevant page.
- [x] Pushover exit alert retries and retained per-session delivery history with outcome filters.
- [x] Group dashboard events by category within each update, prioritize tool permission requests and link to review pages.
- [x] HTTPS exit webhooks with bounded retries and persisted delivery outcomes.
- [x] Configure delivery priorities by event and separate webhook destinations for project budgets and host pressure.
- [x] Owner Web Push subscriptions, grouped notices and internal links for watched exits, host pressure and budget warnings.
- [x] Per-browser delivery history and individual Web Push removal.
- [x] Plain-text HTTPS notifications for topic services such as ntfy.
- [x] Scheduled reporting agents with fresh workflow snapshots, decision summaries, change indicators, blockers and daily digests.
- [x] Retained usage reports by harness, model, client, profile, workspace, workflow and calendar period with JSON export.
- [x] Project and Factory spending cards with estimated amounts, pricing coverage and budget warnings at 80% and 100%.
- [x] Opt-in project spending warnings across the connected dashboard and in background tabs.
- [x] Server-side project spending alerts at 80% and 100% through Pushover or HTTPS webhooks with the dashboard closed.
- [x] Display reported Codex quota windows and reset times on profile checks.
- [x] Read Hermes usage windows and reset times where the configured provider offers a JSON quota report.
- [x] Show Claude Code usage windows from structured rate limit events alongside existing Codex and Hermes quota support.

### Dashboard
- [x] Workspace command palette, keyboard navigation and dedicated conversation pages.
- [x] Browser-local dashboard layouts and split sessions with a read-only second terminal.
- [x] Mobile overflow menu keyboard navigation and touch keys for interactive terminals.
- [x] Account setup and a first-client onboarding guide on Overview.
- [x] Keyboard skip link, named main landmarks, page titles, focus indicators and task-based search across workspace pages.
- [x] Contextual help in workspace search and automated WCAG checks on the visual review fixtures. The six viewport and theme combinations produced 350 captures with no detected violations or browser errors.
- [ ] Review keyboard and screen reader behavior with assistive technology on target devices. Check loading, empty and failure states with live data.

### Mobile
- [x] Opt-in offline fleet counts with pre-login viewing and deletion.
- [x] Mobile approval shortcut, permission countdowns and direct routing from connected-app tool notifications.
- [x] Browser-local saved control-plane addresses with a fresh sign-in at the destination.
- [x] Optional browser dictation with editable preview for structured prompts and chat. Speech recognition tested with a browser fixture.
- [x] Share a control-plane address via a locally generated QR code with separate phone sign-in.
- [x] Background delivery with the dashboard closed via Web Push in supported browsers and installed PWAs.
- [x] Optional DNS-SD advertisement and Android nearby server selection with explicit address confirmation.
- [x] Opt-in Android background checks for session problems and watched exits with a separate, revocable feed key.
- [ ] Verify scheduled delivery and LAN discovery on physical Android devices.
- [x] Android WebView client with a native server picker and signed universal APK packaging in GitHub Releases.
- [x] Opt-in Android app lock with biometric or screen lock confirmation.
- [x] Native Android notifications for connected dashboards, with opt-in event routing and an origin-scoped message channel.
- [x] [Phone pairing](docs/install/mobile.md#pair-a-phone-over-https) over HTTPS with a two-minute, single-use owner code and authenticator challenge.
- [ ] Check pairing, app lock and session renewal on a physical Android device.

### Administration and operations
- [x] Owner health check and downloadable replica, storage and client diagnostics.
- [x] Validate and copy offline standalone state, including project files and daily host metrics during PostgreSQL cutover.
- [x] Review and export 256 recent account events, rotate the owner password and revoke all active dashboard logins across replicas. Include activity in standalone backups and PostgreSQL imports.
- [x] Configure per-client session history retention while preserving pending deliveries and live reports.
- [ ] Deployment-specific restore drills with production data.
- [x] First-run operator account, password sign-in and shared expiring sessions across replicas.
- [x] Named owner, viewer and reviewer access, scoped approvals and revocation across replicas.
- [x] Revocable read-only API keys with time limits and separate history and board scopes.
- [x] Optional owner authenticator verification and single-use recovery across replicas.
- [x] Optional owner OpenID Connect with an explicit issuer, client and subject, tested with a local HTTPS issuer.
- [x] Single-host isolated deployment, failover, rollback, database promotion, restore and load drills. See release validation above.
- [ ] Repeat the pilot and endurance checks across independent hosts and failure domains.
