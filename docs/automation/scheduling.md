[Manual](../README.md#automation) / Automation

# Schedules and webhooks

Schedule recurring runs, request workflow summaries or trigger a workflow from an external service.

## Schedule runs

In **Delegations**, choose a destination and enter the task description. **Additional eligible clients** lets you authorize up to seven other machines per schedule. The first eligible machine to report when due receives the task. Each machine must have the named harness profile already configured for pooled runs. Use interchangeable workspaces and authorize only machines that may receive the prompt. A rate-limit retry stays on the original executing machine. Enable **Schedule runs**, choose a time in your device’s time zone, select a task harness and profile, and check the displayed time before pressing **Schedule run**. An optional runtime limit applies to this run. The control plane stores the description with the operator board and excludes scheduled tasks from MCP inboxes. Keep credentials out of descriptions.

For a reporting agent, select **Workflow digest** and enter up to 1,024 bytes of reporting instructions. At dispatch the server builds a fresh status summary from the selected workflow. It includes stage and task numbers, destination names, states, update times, pause flags, short commit IDs and latest decision actions and times. It omits workflow instructions, repository paths, task results, terminal output and decision authors. The run asks for progress, changes over the past 24 hours, decisions, blockers and next steps. Select a 24-hour interval for daily digests. Open the linked run to review the report.

The prompt asks the harness to avoid tools. Choose a restricted reporting profile because the harness retains its normal permissions. Reporting costs are separate from the workflow budget. If the selected workflow is no longer retained at dispatch, Synaxis skips that occurrence.

**Total runs** defaults to one. For a series, choose 2–31 runs at intervals of one hour, 24 hours or seven days. Intervals use elapsed time, so the local hour can change with daylight saving time. Set a maximum delay shorter than the interval to avoid a backlog of missed runs. Long sessions can overlap if profile and client capacity allow. Each occurrence uses one board entry and can incur charges. The board accepts the whole series or rejects it. **Cancel remaining runs** cancels all waiting occurrences of the same series and leaves dispatched runs alone.

Optional **Maximum host CPU** and **Minimum available RAM** thresholds delay scheduled runs until a recent sample meets both configured conditions. The client and server clocks must agree. Samples older than 30 seconds or more than five seconds ahead block dispatch. Upgrade all replicas and clients before using these options. These checks apply at dispatch and do not reserve memory or enforce runtime limits.

Each entry authorizes a single run in the client's launch directory. It can start after the dashboard closes. The first eligible client report at or after the requested time triggers dispatch. Offline, drained or full clients wait until capacity returns. Set **Maximum delay** to skip stale runs on the next report after the deadline. Leave it blank to wait indefinitely. Among eligible launches, high priority runs first, followed by normal (including automated reviews), then low. Earlier due times win within a priority. Priority never preempts running work. A missing harness or unsupported runtime limit also leaves the task waiting. **Cancel scheduled run** withdraws a waiting task. After dispatch use session controls to stop the process. Completed runs await operator review. By default, a recorded dispatch is never automatically retried. **Retry one rate-limited failure** authorizes one additional structured run per occurrence when a client reports both a nonzero exit code and a provider rate-limit diagnostic. It waits five minutes and respects the original deadline, capacity and resource checks. Interrupted sessions, manual stops and timeouts do not qualify. Retries can repeat effects or costs. Enable this only for repeatable tasks.

## Trigger a workflow by webhook

Configure `SYNAXIS_WORKFLOW_HOOKS_FILE` on each control-plane replica with the same private JSON file. The example below uses two existing MCP-enabled destinations. Replace the key placeholder with a distinct random secret of at least 24 characters for each hook. The inline setting is `SYNAXIS_WORKFLOW_HOOKS`. Restart the replicas to apply changes.

```json
{
  "release": {
    "Key": "<replace-key>",
    "Stages": [
      {"Number": 1, "To": "builder", "Description": "Prepare a release plan."},
      {"Number": 2, "To": "reviewer", "Description": "Review the release plan."}
    ]
  }
}
```

Send a POST to `/hooks/release` with the hook's bearer key and a JSON body such as `{"Event":"build_42"}`. Use a non-sensitive event ID of 1–48 letters, digits, underscores or hyphens. The event ID appears on workflow tasks. The request cannot supply instructions or destinations. Review and approve each stage in Factory. Delivery alone never launches a process.

Repeated deliveries return the same workflow ID while the workflow remains on the board. Another event for that hook receives HTTP 409 until the active workflow closes. Retrying after board eviction can create a new workflow. Configure up to 32 hooks, each with 2–12 tasks. Use a protected connection when sending keys. Keep the endpoint off public networks.
