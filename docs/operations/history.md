[Manual](../README.md#operations) / Operations

# History and analytics

Find previous runs and understand what the server retains about usage and costs.

## Session history

**Read conversation** opens a saved chat without starting the harness or sending a prompt. This option appears for owners when the original client has [full conversation history](../workspace/resume.md#full-conversation-history-on-another-device) enabled. Connect that client to retrieve the messages. The server keeps a recording indicator on the history entry. Recording expiry is independent of the server history limit.

In **History**, expand a session and choose **Organize session** to set a shared title, assign a session group, add up to ten tags, pin the record or archive a finished session. Use **Filter by session group** to compare related runs across clients, including the usage totals for matching sessions. Group names use up to 48 letters, digits, hyphens or underscores. Archived entries stay available in **Archived** and **All**. Organizing records does not extend retention. Titles and tags are stored as plaintext metadata.

Open **History** to filter by client, time range, tool, profile, workspace, status or session ID. Expand a row for the timeline. View a retained session or prepare a fresh launch using its recorded settings. Older records may lack the working directory. The default retention target is 250 sessions per client. It saves the session ID, tool, profile name, explicitly selected working directory, status and observation times, plus requested limits, alert state and retry metadata. It also stores optional monitoring settings and interval aggregates. It excludes terminal input, output, credentials and individual resource samples. Use profile names that are safe to display. The operator can also read these records through `GET /history` with the same bearer key as `/api`.

To change retention, set `SYNAXIS_HISTORY_LIMIT` to a whole number between 100 and 2000 on every control-plane replica. Restart the servers and check **Settings → System health**. Changes take effect on the next session lifecycle update for each client. Live reports and pending exit deliveries can temporarily exceed the target. Lowering the target permanently removes older metadata and reduces the history available to reports and budget calculations. Back up before reducing it. Raising it does not restore deleted records.

Updated clients report numeric usage when a structured Codex, Claude Code or Hermes run exits. History sums the matching records, including those beyond the visible page, and shows how many reported a USD cost. Missing values stay unknown. Cache counts are separate because they may overlap input counts. Provider definitions differ. These figures are for comparison, not billing. The client skips malformed records and lines over 256 KiB. Older clients, interactive terminals and text-only Hermes sessions provide no totals.

Times describe when the server first observed a session and when it learned the session had ended. If a client goes offline, the dashboard shows its previously running sessions as **unconfirmed**. When the client reports again, a session missing from its list becomes **interrupted**. This can also happen if the client evicted a session before the server saw its final status.

## Analytics

Group retained runs by harness, client, requested model, profile, workspace, workflow or local day and month. Select inclusive dates and export the summary as JSON. The dashboard separates estimated USD from provider-reported costs and counts missing reports. Workflow links depend on the current task board. Older attempts can lose that association. The model field records the requested override, which may differ from what a provider used. The dashboard does not infer model prices.

[Storage and backups](maintenance.md) · [Encrypted browser snapshots](../workspace/resume.md#save-a-local-snapshot)
