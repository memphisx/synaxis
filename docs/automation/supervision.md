[Manual](../README.md#automation) / Automation

# Activity and supervision

Watch for quiet sessions and ask an agent on another machine for a review.

## Activity monitoring

In a running session choose **Monitor activity**. Set a quiet alert, a summary interval, or both. Enter 10 to 86400 seconds per interval. Blank fields turn off the corresponding feature. Saving restarts both timers.

- **Needs attention** links to online sessions without new terminal bytes for the configured duration. Acknowledge once to silence the request for all operators until activity resumes. An optional CPU threshold (1–100%) restarts the quiet timer on samples at or above the threshold. This also delays quiet-triggered supervisor reviews. A quiet session may still be working. If the last line of an interactive harness resembles a yes/no or Enter prompt, Overview and Inbox suggest checking Terminal. This is a hint. The supervisor receives only a fixed description, never the prompt contents. Synaxis never stops it or sends keystrokes in response to silence.
- **Activity summaries** report new output bytes, peak sampled CPU and peak resident memory for each completed interval. The most recent interval appears in the session. Expand the interval count in session history to see up to 12. These measurements cannot establish how much of a task is complete.
- The control plane measures activity from client reports even when the dashboard is closed. A five-second reporting gap or server restart clears partial intervals and restarts the quiet timer. Settings and completed summaries survive restarts. Quiet notifications appear in the dashboard only.

## Supervise a session from another client

Select a running session and choose **Supervise**. The destination must be a different online client paired through the dashboard or registered in `SYNAXIS_MCP_KEYS` with a supported task harness. Choose its harness and an authenticated profile. Add optional context (up to 2048 bytes) and select **Schedule supervisor**. This authorizes one automatic run, even if the dashboard closes.

- If a second eligible reviewer has the same harness and profile name, expand **Backup client** to select it and a delay. The timer starts when the alert puts the review in the queue. After the delay, the first eligible client to report takes the review. Each uses its own local profile, permissions, capacity and spending limits. The board shows which client took the review. Dispatched reviews are never resent to another machine. Supervisor runs cannot have supervisors of their own.
- **Ignore successful exits** is on by default. A clean exit marks the watch skipped. Turn this option off to review every outcome, including a successful exit.
- Optionally review unacknowledged quiet alerts or pending tool permissions while the source is running. Set the quiet interval in **Monitor activity** first. The first matching event consumes the watch, including an active alert seen on the next report. The review describes a snapshot that may be out of date by the time the destination has capacity. It cannot answer permission requests or acknowledge alerts.
- A supervisor can have its own optional runtime limit, enforced on the destination. When set, a destination without timer support leaves the review waiting.
- Without these alert triggers, the control plane waits for a source report confirming an exit or a missing session. A network disconnect alone leaves the watch active. Once triggered, the task waits for a fresh destination report with a free session slot and the selected tool. Cancel a watching or waiting task in **Supervision**. To stop a launched supervisor, open its session and use **Stop gracefully**.
- **Review structured provider errors** can trigger the same one-time review for sign-in, quota, rate and context limits or three unclassified error events. The worker matches phrases in structured error records. Ordinary assistant messages and interactive terminal output are excluded. Detection is approximate. A later successful result clears the live indicator but cannot withdraw a triggered review. Session history retains the last reported category.
- The prompt includes the source client name, session ID, a normalized outcome and your notes. It omits the transcript, profile name and raw errors. Notes are stored with the task and passed to the supervisor as part of the prompt. Avoid sensitive information.
- The prompt asks for recommendations only. The harness retains the permissions of its destination profile and may incur charges. Use a restricted profile and working directory. Resource settings from the source session do not transfer to the supervisor.
- After a confirmed failure, the owner can expand **Retry failed review** and choose **Retry once**. Inspect the previous session for changes first. The new attempt keeps the same client, profile, time limit and admission checks. The board retains the previous run ID and retry time. Interrupted reviews cannot be retried because the original process may still be running.
- **View session** opens the supervisor output. **Save review** records your own summary privately on the operator board. **Draft follow-up** copies the summary into an editable assignment form. Verify the recipient and text before assigning. Supervisor tasks and reviews are excluded from MCP inboxes.

Watches survive control plane restarts. Synaxis records a dispatch before sending it. If dispatch was recorded but queue storage failed or the worker was replaced, the next destination report marks the absent run interrupted. It does not automatically retry a potentially billable run. Use activity monitoring below to configure quiet alerts.

## Review history and next steps

Open **Supervision → Review history** to see the client and time for each transition, including queueing, backup dispatch, review and publication. The task keeps up to 16 transitions. **Review prompt** expands the normalized trigger and the instructions sent to the reviewer.

When a review triggers, the dashboard suggests a next step using the original reason and the latest source report. A pending permission opens Approvals. A sign-in failure can open the affected profile. Other suggestions lead to the session, client or history. Opening a suggestion cannot type into the terminal, approve a request or restart a session. A generated review never selects the action.
