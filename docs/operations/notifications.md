[Manual](../README.md#operations) / Operations

# Notifications

Choose connected dashboard alerts or send events through Web Push, Pushover or an HTTPS webhook.

[Browser preferences](#browser-preferences) · [Web Push](#web-push) · [Project spending](#project-spending) · [Optional exit alerts](#optional-exit-alerts) · [Pushover](#pushover)

## Browser preferences

In **Settings**, choose dashboard pop-ups separately from background notifications. Enable **Background notifications** to select event types for this device. Connectivity, session exits and budget warnings are opt-in for new browsers. Turning off background notifications preserves the individual switches. Background notices require permission and a connected hidden tab on HTTPS or localhost. They omit names, costs and session content.

When multiple events of the same type arrive together, the dashboard shows one pop-up with a count. Tool permission requests appear first. Use the action on the pop-up to open the relevant page and review individual items. Updates arriving separately can produce separate pop-ups.

Under **Settings → Quiet hours**, set a daily interval in this device’s local time. The default interval runs from 22:00 through the night until 07:00. Muting is off by default. During the interval, Synaxis skips dashboard pop-ups and background alerts without replaying them later. Tool permission requests can still interrupt you unless you turn off the exception. Check Approvals, Inbox and Projects for current activity. Quiet hours leave Pushover watches unchanged.

## Plain-text alerts

Set `SYNAXIS_TEXT_WEBHOOK` to an HTTPS endpoint accepting a plain-text POST, such as a private ntfy topic URL. Use it as the only default alert destination. Protect the topic from public access and keep its URL private. Send a test by ending a watched session. The message gives the event category, any configured priority and the page to open. It omits names, identifiers and session content. Budget and pressure webhook overrides still receive JSON at their own destinations.

## Web Push

Use this when you want watched session exits, project budget warnings and host pressure alerts after closing the dashboard.

1. Serve Synaxis over HTTPS. Set `SYNAXIS_WEB_PUSH_CONTACT` to an operator-controlled public HTTPS contact page on all replicas. Browsers’ delivery services receive this URL. Leave both default webhooks and Pushover credentials unset. Event-specific webhooks still take precedence.
2. Sign in as the owner in a browser that supports Push API and service workers. Open **Settings → Web Push**, choose **Enable Web Push** and grant notification permission. In the Android app choose **Use browser sign-in** to use the browser for this feature.
3. Enable an exit watch on a test session and close the dashboard. End the session and check the notification. Select it to open History. Delivery depends on browser and operating system settings.
4. Use **Disable on this browser** before giving up a shared device. For a lost device choose **Remove all browsers** and enroll your remaining devices again. Signing out leaves registrations active.

Open **Browsers and delivery history** to remove a single registration or check the last 48 delivery attempts across browsers. Match the browser identifier on the device before removing it. Accepted means the push service took the message. It cannot confirm whether the device displayed it. Clearing all browsers also clears this history.

The server accepts up to 12 browser subscriptions using Google, Mozilla and Apple browser delivery endpoints. Web Push sends only the destination page. The service worker supplies fixed text and groups notices by destination. Push messages expire after 30 minutes. Quiet hours apply to connected dashboard alerts only. An accepted delivery means at least one browser service accepted the request. The server retries transient failures only when none accepted, and removes expired registrations.

The signing key and registrations live in the private state directory or shared database. Protect backups accordingly. Restoring an older backup may restore registrations you previously removed. Clear registrations after a restore when needed.

## Project spending

[Enable project budget alerts](../workspace/projects.md#set-a-spending-target) to use the server channel even with the browser closed. Browser preferences are separate.

## Optional exit alerts

Choose a default delivery channel across all replicas. To send HTTPS webhooks, set `SYNAXIS_EXIT_WEBHOOK` to the destination URL and leave the Pushover settings empty. For a mounted secret use `SYNAXIS_EXIT_WEBHOOK_FILE` in the server environment. Keep the URL private. Redirects are disabled. The server posts JSON like this example.

```json
{"event":"session.exit","client":"desk","session":"example-id","tool":"Codex","outcome":"exited"}
```

The webhook receives the full session ID. Deduplicate by client and session. Return a 2xx status to acknowledge delivery. HTTP 429 and 5xx responses are retried. Pending deliveries use the currently configured channel.

## Route alerts by event

Exit alerts, project spending and sustained host pressure use the default channel. Set `SYNAXIS_BUDGET_WEBHOOK` or `SYNAXIS_PRESSURE_WEBHOOK` to send that category to a separate HTTPS endpoint. The override receives JSON only. A failed delivery stays on the selected route. Use the same settings on every replica.

To lower the priority of session exits and raise the priority of resource warnings, set the following optional environment variable.

```dotenv
SYNAXIS_ALERT_PRIORITIES=session.exit=low,host.pressure=high,project.budget=normal
```

Each listed event gains a `priority` field in webhook deliveries or the corresponding [Pushover priority](https://pushover.net/api#priority). Omit an event to preserve its default payload. Host warnings still require thresholds under Clients. Project warnings require an enabled budget alert.

## Pushover

Set both variables on the control plane or in its Compose `.env` and recreate the service with `docker compose up -d --wait`.

- `SYNAXIS_PUSHOVER_TOKEN` is the API token for your [Pushover application](https://pushover.net/apps/build).
- `SYNAXIS_PUSHOVER_USER` is the destination user or group key. See the [message API](https://pushover.net/api) for account setup.

Leave all channel settings empty to disable external delivery. The dashboard still shows local notifications. With delivery enabled, select **Notify on exit** before starting a session, or toggle it next to the running session. The initial browser preference is off. The control plane sends alerts even when the browser is closed. Pushover requires outbound HTTPS to api.pushover.net. Pushover alerts include the client name, harness, short session ID and a general outcome. They exclude profile names, raw errors and terminal content.

A watch triggers on observed exit, failed launch, forced stop or interruption. An offline client alone does not trigger it. In **History**, filter by Watching, Pending, Accepted or Failed. Counts follow the current session filters. Expand a session to see when each recorded attempt finished and whether the server scheduled a retry, the provider accepted the message or delivery failed. Acceptance does not confirm that a device displayed the alert. Older records can have an attempt count without timestamps. History refreshes every ten seconds while a retained delivery is pending and the page is connected. The server retries network or server failures twice, after 10 and 20 seconds. Pending alerts resume on restart while retained in history. If the provider accepted a request but the response or local status update was lost, a retry may produce a duplicate. Re-enabling delivery sends pending alerts to the currently configured recipient.
