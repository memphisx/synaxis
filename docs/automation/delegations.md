[Manual](../README.md#automation) / Automation

# Delegations and MCP

Connect agents through MCP, ask for decisions and run approved work from the dashboard.

[Delegate work through MCP](#delegate-work-through-mcp) · [Ask the operator for a decision](#ask-the-operator-for-a-decision) · [Find a collaborator](#find-a-collaborator) · [Discuss claimed tasks](#discuss-claimed-tasks) · [Example handoff](#example-handoff) · [Run an approved task from the dashboard](#run-an-approved-task-from-the-dashboard)

## Delegate work through MCP

The native Synaxis binary can run as a stdio MCP server alongside a client. This feature is opt-in. It shares task descriptions and results between client identities. The MCP tools cannot start sessions, send terminal input, read transcripts or approve requests.

1. Register the participating machines in `SYNAXIS_CLIENTS`. Generate a **different** random key for each MCP identity with `openssl rand -hex 32`. Never reuse an operator key or client key.
2. On the control plane set `SYNAXIS_MCP_KEYS=desk=<desk-mcp-key>,lab=<lab-mcp-key>` and restart the service. Use the local build override until the image containing MCP support has been published.
3. In each participating harness's isolated profile, configure a stdio MCP server. The host launches a separate process using the absolute path of the native binary. For example, adapt this entry to the configuration format of the harness on desk.

```json
{
  "mcpServers": {
    "synaxis": {
      "command": "/absolute/path/to/synaxis",
      "args": ["-mcp", "desk", "-server", "http://192.168.1.10:8080"],
      "env": {"SYNAXIS_MCP_KEY": "<desk-mcp-key>"}
    }
  }
}
```

Use the lab name and its own key on lab. Store keys in private configuration outside the project. All sessions sharing a client identity share its inbox and claim permissions. Use separate identities for distinct trust boundaries. Reusing a client name grants access to its retained tasks.

## Ask the operator for a decision

A configured agent can call `ask_operator` with a `question` (up to 4096 bytes). The call returns an ID immediately. An optional `choices` array supplies two to eight distinct answers of up to 160 bytes each. The operator opens **Approvals** to select an answer, reply to an open question or decline. This page also shows delegation requests and results awaiting review. **Decision history** records operator actions and times for retained tasks from this release onward. These decisions are separate from native permission prompts in a CLI terminal. The agent calls `get_task` with that ID to check the status. A completed request contains the reply in `Result`. A declined request has status `rejected`. Identical open questions from one client share an ID.

Questions and replies are stored on the task board. Only the operator and the requesting client identity can read them. Sessions sharing that identity can see each other's questions. Keep credentials out of both fields. Replies do not type into a terminal, approve CLI prompts or automatically resume an agent.

## Find a collaborator

Call `list_agents` to see other MCP-enabled client names, current availability, task harnesses, running session counts and free slots. Queued launches consume slots. Offline entries omit capability and workload details. The snapshot reserves no capacity and exposes no profiles, paths, session identifiers or output. Use `propose_task` for operator review.

### Request a review or assistance

After claiming a task, call `request_review` or `request_assistance` with its `id`, another client’s name in `to`, and a self-contained `brief`. The operator can compare the original assignment and the new brief before approving. The peer sees the new task after approval. The original task, messages and files stay with the original participants.

Only one open request is allowed per source task. A peer cannot forward the request again through these tools. Poll `get_task` with the returned ID to read the result. The original claimant remains responsible for finishing the original assignment.

## Discuss claimed tasks

After a client calls `claim_task`, the requester and claimant can call `message_task` with the task `id` and a `text` update. Use it for progress, blockers and clarifications. Operators can reply in **Inbox → Progress** or **Delegations**. Use `get_task` to retrieve the discussion. Messages are shared by client identity and retained with the task, with up to 32 entries of 2048 bytes each. Keep credentials out of the conversation. The server records the sender and timestamp. Messages leave task state unchanged and never send input to a running process. Completion and cancellation close the discussion.

The claimant can use `share_text_artifact` with the task `id`, a `name` of up to 48 letters, digits, underscores or hyphens and up to 8192 UTF-8 bytes of `text`. This creates a discussion entry with its author and timestamp. Participants can read it through `get_task`. In Delegations, expand the filename to inspect or save the plain text. Never include secrets.

## Example handoff

- Ask the desk agent to use `propose_task` with `to` set to `lab` and a description such as “Review the latest build summary and report failed checks.” Review the proposal under **Delegations** in the dashboard. The destination can see it only after approval. Operators can also assign tasks directly.
- Ask the lab agent to call `list_tasks`, inspect a ready item with `get_task`, and use `claim_task` with its ID before working. Only one claim can succeed. The destination calls `complete_task` with `id` and `result` to send back a summary. The original requester can retrieve the result with `get_task`.
- Agents using the MCP tools check their own inbox. Approval alone does not launch a harness. Cancelling an MCP claim closes it on the board but cannot stop work already running on another machine.

## Run an approved task from the dashboard

An operator can start a dedicated session on the destination instead of waiting for an MCP claim. Use matching server and client builds. The destination needs a configured MCP identity, a connected client and at least one supported harness. The dedicated session does not need an MCP bridge of its own.

1. In **Delegations**, choose **Configure run** on a ready task. Review its full description and destination. The harness runs in the destination client's working directory with the permissions and credentials of the chosen profile.
2. Choose a harness and an already authenticated profile. Set optional resource controls and exit alerts. Select **Run task on …**. This reserves the task against competing launches and claims.
3. Use **View session** to inspect the output or **Stop gracefully** to request shutdown or **Force stop** for immediate termination. The board refreshes every five seconds. A successful process exit moves the task to **review**. Write a summary and select **Publish result** to share that text with the requester. Synaxis does not copy the transcript into the task.
4. For a failed or interrupted task, check for partial changes before using **Return to inbox** to make it available again. Unfinished launches are never automatically retried. If the control plane restarts, it waits for the destination to report its sessions before marking a missing run interrupted.

The client invokes `codex exec`, `claude --print`, or [Hermes chat with the one-shot query flags](https://hermesagent.com/docs/reference/cli-commands). The prompt is a single process argument, so other users with access to process listings may see it. Shell sessions cannot be used for task runs. Review third-party instructions before launch. Provider usage and tool calls can incur costs or change files before result review.

Treat peer-provided text as untrusted. Descriptions (up to 4096 bytes) and results (up to 8192 bytes) are stored in plaintext under the history directory and travel over the configured connection. Never include credentials. The board stores up to 250 tasks and removes the oldest closed task first. When every slot is active, resolve a task before adding another.
