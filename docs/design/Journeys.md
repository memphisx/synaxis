# Working in Synaxis

This is a proposed product design. The clickable review uses fictional data. Nothing in it talks to your machines. Open **Try a flow** in the sidebar to jump to a scenario. On phones use the menu at the top left. Reload to reset.

## What belongs on screen

**Conversations** occupy the central area. The sidebar shows **New conversation**, **Machines**, search, **Needs you** and recent conversations. A status explains what the user can do next. On a phone the list and conversation are separate screens. A notification opens the same conversation as a click in the list.

**Machines** is where the user connects computers, sees what each one can run, manages accounts and opens work already in progress. A person who already knows which conversation they want can go straight there from search.

**Working together** starts in the conversation with the evidence an agent is being asked to review. The user can follow each agent independently. The result returns to the request that triggered it.

## Walkthroughs

### 1. Get from an empty install to a first message

Try **First visit**. Create the owner account once. Connect a computer. Verify the matching phrase on both devices before approving it. Show detected tools as soon as that machine connects. If approval expires, issue another code without creating a second machine. If the computer already belongs to this workspace, open it.

On Atlas, choose Claude Code. Follow its browser challenge. Return to the same account and verify it on Atlas. Choose **Start chat**, write a request and send. The first message names the conversation. The selected provider, account, computer and folder stay visible before sending. No project, team, budget or model selection is required.

Installation still requires the client on each machine. The short code and matching phrase are proposed pairing UI. This demo simulates account creation and the provider challenge.

### 2. Continue existing work

Try **Find a conversation**. Atlas shows the work it already knows about. Each entry has a meaningful name, folder, state and action. Open a working thread where it is running. Resume an idle thread with the existing account. Selecting an already open thread brings the existing view forward. Keep technical IDs in Details.

When the provider exposes only a saved conversation, say **Resume**. When it only supplies metadata, say **Details** and explain the limitation. Never imply a live connection when only a snapshot exists. A terminal connection to a shared provider does not give Synaxis ownership of its background process.

Switch between Chat and Terminal without losing the draft. Show which view supports an interactive prompt. Going back must retain the selected machine and conversation. Reopening a URL must never start another process.

### 3. Restore access during work

Open **Review API changes**. Write a draft, select **Reconnect Claude** and finish sign-in. The selected computer, profile and conversation are already known. Try the failure path. Keep the draft and show the machine that rejected the login. Retry or close. Check whether the running CLI accepted the new login before offering to restart it. Never replay the last request automatically.

Open **Trace a slow build** to test a dropped machine connection. Keep the conversation readable and mark it disconnected. Reconnect and let the user decide when to send the draft.

### 4. Review and delegate

Open **Fix retry logic**. Inspect the exact command and patch together. Allow once or decline. A refusal returns to the agent with the reason or a request for another approach. Approvals expire when the requesting run ends.

Choose **Ask another agent**. Pick a compatible agent on a different computer. Inspect the proposed instructions, files and destination. Send once. Show the review underneath the original conversation. Open the reviewer, simulate completion and return to the parent. The finding is visible in context. Review does not authorize publishing a change.

For larger jobs, use this same pattern repeatedly. The parent holds the goal, owners, blockers and latest summary. Child conversations show individual work. A failed child can be retried independently. Do not start dependent work until its inputs are available. If no eligible machine exists, explain the missing requirement and offer to connect one.

### 5. Leave work running

Choose **Notify me**. Pick completion, failure or a second agent to investigate a failure. Confirm the recipient and what will be shared. The default response is a report. Authorizing edits or another retry is a separate decision. Open the resulting notification back at the relevant event. If delivery fails, the unresolved item stays in **Needs you**.

Use **Details** for resource limits, monitoring and stop. Show what the limit applies to and whether the client can enforce it. Stopping a managed run and closing a view of external work must have different labels. Machine shell access is a separate, explicitly enabled machine action.

## First visits and returning work

A page with no records offers one next step in the center. For example, Delegations offers **Pair a client** until a destination exists, then **New task**. The assignment form opens only on request. Inbox and Approvals explain which events will appear automatically. A failed request is an error. A filter with no matches keeps the search and filters available.

## Delegations in the dashboard

Choose **New task**, pick a destination, describe the work and assign it. Turn on **Schedule runs** to choose timing and execution constraints. For immediate assignments, the destination can claim the work or the operator can configure a run.

The queue puts questions and decisions first. Filter by responsibility or search descriptions and messages. Selecting a task opens its instructions, participants and the actions available at that stage. On a phone, **Back to tasks** restores the queue. For a running task, check CPU and memory and open the linked session for the conversation or terminal.

## Monitoring

Keep CPU and memory values visible alongside active sessions. Overview adds recent trends. Session details keep the longer history, limits and controls. The focused conversation keeps current usage in the header. Projects, Factory, Supervision, History and Analytics remain accessible from the dashboard navigation.
