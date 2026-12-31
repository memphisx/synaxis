[Manual](../README.md#everyday-use) / Everyday use

# Dashboard and inbox

Find running work, review decisions and tailor the dashboard to your device.

[Navigate](#navigate) · [Review decisions](#review-decisions) · [Operator inbox](#operator-inbox) · [Customize Overview](#customize-overview)

## Navigate

Open http://127.0.0.1:8080 and create your account or sign in. Use the sidebar on desktop or the bottom bar on mobile. The workspace pages support browser back and forward navigation. Switching pages keeps the selected session and its chat draft available. The Inbox badge counts unread items on this browser. Use More on phones for additional pages.

Open **Getting started** on Overview for client setup, profile checks and first-session guidance. It opens automatically when there are no known clients.

Open **Search** and expand **Help with** the current page for task guidance. Typing a search hides the guide.

Use **Search** or Ctrl+K (⌘K on macOS) to jump to a page, client, project, workflow or reported session. Combine a client name with a harness, title or tag. Arrow keys select a match, Enter opens it and Escape closes search. Ctrl+K stays with the terminal when it has focus. New sessions open on a dedicated conversation page. **Open conversation** and session tabs open the same view from Sessions. Switch between Chat and Terminal or use **← Sessions** to reach monitoring and controls. The address identifies the client and managed session. Reopening it never starts a new process.

## Review decisions

**Review decisions** in the header opens Approvals when questions, stage decisions or online tool requests are pending. Tool permission cards show a countdown based on the browser clock. The worker enforces expiry. With background notifications enabled, tapping a tool request opens Approvals. Budget notices open Projects, connectivity notices open Overview and session exits open History. Quiet sessions and task updates open Inbox.

## Operator inbox

**Inbox** groups questions, pending approvals, quiet alerts, failures, reviews and completed task results. Filter by type, search text or show only unread items. Read markers stay in browser storage and are separate from replies, approvals and acknowledgements. A new task state or quiet interval gets a fresh marker.

**Delegations** contains ordinary handoffs and questions. **Supervision** lists automated review jobs and lets you schedule a one-time review for a running session. Approval makes a task available to the destination. Starting a run from the dashboard still requires a separate launch decision.

## Customize Overview

**Settings** saves the theme, session view and dashboard notification preferences in this browser. You can enable exit alerts by default for new manual launches when the server supports it. Existing watches stay unchanged.

Overview shows running sessions across online clients and two-minute usage charts for the fleet. Quiet alerts appear first. Session memory sums the reported resident memory of those running sessions. Choose a session to inspect it, or choose a client to open its launch controls. Select a tool, name a profile and start a session. Click the terminal to type. Stop forcibly terminates the process group. Prefer exiting normally to save work. Ctrl-C stops the foreground client. Run `kill "$server_pid"` to stop the server.

Expand **Dashboard layout** on Overview to save up to 20 named views in this browser. Choose metrics, usage chart, client list, compact rows and the Quiet only filter. Selecting a saved layout makes it the default for the next visit.
