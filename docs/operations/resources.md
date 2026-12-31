[Manual](../README.md#operations) / Operations

# Resources and capacity

Monitor host usage, set limits and control where new work runs.

[Read host metrics](#read-host-metrics) · [Manage client capacity](#manage-client-capacity) · [Client spending thresholds](#client-spending-thresholds) · [Per-session limits](#per-session-limits) · [Sampling limits](#sampling-limits)

## Read host metrics

The **Clients** page shows the client OS, architecture, logical CPU count, available tools and resource limit mode. Clients report uptime and system load where supported. Host meters sample whole-machine CPU, RAM and the home volume every ten seconds. Aggregate network rates use the change between two host counter samples. They include local traffic and can include virtual interfaces. The client samples even when nobody has the dashboard open. **Recent host usage** shows the last 60 readings (about 10 minutes) for CPU, memory and the busiest reporting GPU. Expand **Sample values** for timestamps. Offline readings are labeled with their last sample time. On startup each discovered harness receives a bounded `--version` probe with a temporary home. Only recognized numeric versions are reported. Session CPU and resident memory totals cover running Synaxis sessions only. CPU can exceed 100% across cores. Upgrade the client binary to enable machine and profile discovery.

Set `SYNAXIS_HOST_HISTORY=1` on a client before starting it or installing its service to keep a one-hour CPU and RAM chart across restarts. Once a minute the client writes up to 60 timestamped readings to a local file under `~/.synaxis`, scoped to the client name and server URL. It includes these readings in host reports. Expiry runs while sampling. Stopping the client or disabling the option leaves its last file on disk. This optional local file is independent of the control plane’s daily history. Updated clients also include the busiest GPU in the local file when available.

### Last 24 hours

In **Clients**, select a machine and expand **Last 24 hours**. Each bar shows the highest observed utilization in a ten-minute interval. Select a bar to inspect minute peaks, or expand **Minute peaks** to browse the whole day. Gaps mean no readings arrived. Times are displayed in the browser’s time zone. These are sampled peaks. Brief spikes between samples may go undetected.

The control plane records peaks for CPU, RAM and the busiest GPU per minute by receipt time, including when all browsers are closed. A disconnected machine remains listed for the day even after the live connection data expires. The daily view refreshes once a minute while open. Collection starts after the control plane upgrade. No client setting is required.

Standalone installations need a persistent history directory. The server reuses 25 hourly file slots per machine, so older files may remain on disk when reporting stops. PostgreSQL installations share a logged metrics table across replicas and prune rows older than 25 hours. The dashboard exposes the rolling day, including the partial first minute. Session charts have their own shorter window.

### Sustained usage warnings

On an updated client, open **Session capacity → Host warnings**. Enter the CPU, RAM or busiest GPU usage percentage and save capacity. Zero disables a threshold. Warnings trigger after three consecutive high readings and clear after three normal readings. They never stop running work. A missing GPU reading does not count as zero.

Dashboard alerts follow **Settings → Host resource warnings**. With a server notification channel configured, Synaxis also sends warnings through Pushover or the HTTPS webhook (event `host.pressure`) even with the dashboard closed. Delivery is best effort with up to three attempts. Thresholds are stored with client capacity. A prolonged disconnect may reset warning state.

### GPU utilization on Linux

Select a machine in **Clients → Host resources**. Each GPU bar shows device utilization. The accompanying VRAM figures show used and total memory when available. These are whole-device readings across all processes. Synaxis displays up to 16 devices and does not enforce GPU limits.

- **NVIDIA** requires [nvidia-smi](https://docs.nvidia.com/deploy/nvidia-smi/index.html) on the Linux client's PATH. The client allows two seconds per query.
- **Other Linux drivers** can expose `gpu_busy_percent` and optional VRAM counters through `/sys/class/drm`. These readings remain available if the NVIDIA query fails.

NVIDIA indices and DRM card numbers are independent. The client compares PCI addresses locally to avoid counting the same device twice. It sends numeric readings and the card index with a source flag. Missing utilization is omitted, while a measured zero appears as 0%.

## Manage client capacity

Set **Maintenance starts** and **Maintenance ends** in the browser’s local time and choose **Save capacity** to schedule a single launch pause of up to 31 days. Keep worker and server clocks synchronized. The worker persists the window across restarts. Running sessions continue and launches resume at the end unless manual drain remains on. To cancel the scheduled pause, choose **Clear window** and save. Waiting tasks can still expire during maintenance.

**Clients → Session capacity** sets a per-client limit of 1 to 12 concurrent sessions, with 12 as the default. On supporting clients, **Sessions per profile** also limits each harness and profile pair independently. Set it to 0 to use only the client limit. Profile names match regardless of case. Running sessions and pending launches consume slots. Lowering the limit leaves active processes alone. **Drain client** pauses new launches, retries, follow-ups and supervisor launches while existing sessions continue. Wait for the live count to reach zero before maintenance. **Resume launches** restores availability, including for waiting supervisors. The client saves confirmed settings in `~/.synaxis/capacity-NAME.json` and reports them after restart.

An empty New session form can suggest another online client in the same group with more available capacity for the selected harness and existing profile. Confirm the destination and workspace before starting.

## Client spending thresholds

In **Clients → Session capacity**, set a client budget or a budget applied separately to each harness and profile pair. Zero disables the corresponding check. The control plane checks retained usage before dispatching new manual sessions, follow-ups, scheduled runs and supervisor sessions. Reported USD takes precedence over an estimate. Unpriced runs, history eviction, concurrent launches and work already in progress can result in higher actual spend. Older control planes do not enforce these settings.

## Per-session limits

Choose a client and enter CPU percent or memory in MiB before launch. Leave a field blank to omit that limit. CPU is measured in units of one logical core, so 50% means half a core and 200% means two cores. On updated clients, **Adjust limits** changes one value at a time while the session runs. Enter zero to remove that limit. A watchdog can be enabled after launch. A Linux kernel-limited session must have started inside its own group to allow live changes. Reducing a memory limit can terminate processes. The dashboard and history reflect the latest reported settings.

**Runtime limit** accepts 1 to 10,080 minutes. The client starts a fresh timer for each run, including follow-ups and retries, and enforces it even when disconnected. Leave it blank for unlimited time. A timeout or **Stop gracefully** sends SIGTERM to the process group and allows ten seconds for cleanup before a forced stop. **Force stop** sends SIGKILL immediately. A stopped or timed-out workflow stage is recorded as failed even when the harness exits cleanly during shutdown.

**Stop thresholds** are available on macOS and Linux clients with `ps`. The client samples the process group every two seconds, even while disconnected. It forcibly stops the group after three consecutive CPU readings or two consecutive resident-memory readings above the threshold. Three consecutive missing readings also trigger a stop. This is a watchdog. Short spikes, detached processes and separate job-control groups can escape it. CPU averaging depends on the host's `ps` implementation. Forced termination can lose unsaved work.

**Kernel limits** require Linux with a delegated [cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html) subtree, enabled CPU and memory controllers and permission to launch into a child cgroup. On the client, set `SYNAXIS_CGROUP_ROOT` to that directory before startup. The client probes both controllers and a test launch, then creates a child group for each limited session. It applies `cpu.max` and/or `memory.max` before launching the tool. CPU is throttled. Memory pressure may cause the kernel to kill processes. Swap is not limited separately. These controls are for cooperative workloads, not hostile-code isolation.

If the configured probe fails, the client exits. A failed kernel-limited launch never falls back to a watchdog or an unrestricted process. To exercise the probe in tests, set `SYNAXIS_TEST_CGROUP_ROOT` to a writable delegated subtree and run `go test -run TestDelegatedGroup -v` on Linux.

## Sampling limits

- CPU and resident memory are sampled every two seconds via ps by process group. Detached children and separate job-control groups can be missed. Reported process-group usage can differ from kernel cgroup accounting.
