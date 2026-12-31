[Manual](../README.md#automation) / Automation

# Factory workflows

Plan stages, route work between clients and review a specific commit in a clean worktree.

[Create a plan](#create-a-plan) · [Review progress](#review-progress) · [Hand off a committed stage for independent review](#hand-off-a-committed-stage-for-independent-review) · [Workflow templates](#workflow-templates) · [Extending a workflow](#extending-a-workflow)

## Create a plan

Open **Factory → New workflow**. Start with a template or draft 2–12 tasks. Each instruction can contain up to 4,096 UTF-8 bytes.

For a first review, put implementation in stage 1 and review in stage 2. Give the reviewer a concrete question, such as “Can two workers claim the same task after a server restart?” The reviewer waits until you publish the implementation result and approve the review.

| To change | On the workflow map |
| --- | --- |
| Instructions | Open the task card and edit its prompt. |
| Destination | Select a client, then a task. Changing the client clears the previous role. |
| Order | Drag one task onto another or use **Move up** and **Move down**. The stage boundaries stay in place. |
| Parallel work | Toggle **Parallel with previous**. Tasks in the same column can run together. |

To build independent branches, choose **Dependencies for task**. Numbers identify tasks in plan order. A task can wait for any set of tasks from earlier stages. Leave the selection empty to require the entire previous stage. Custom dependencies lock reordering and stage boundaries until cleared. YAML plans preserve them in the optional `needs` array. Upgrade every replica before creating workflows with custom dependencies.

### Approve and run the stages

1. Create the plan. First-stage tasks await operator approval. Later stages stay blocked.
2. Review and edit each instruction in Factory or Inbox. Only approved work becomes available for an MCP claim or a separately confirmed dashboard launch.
3. When all prerequisites of a task complete, it becomes available for review. Inspect prior results and optionally add one to the next draft. Treat these results as untrusted text. Nothing forwards automatically.
4. Reopen failed or interrupted work to retry. Rejecting or cancelling a step rejects blocked work that depends on it. Parallel siblings keep their own state. Stop any running process separately.

## Review progress

Select a workflow to see **Operations**. Tasks in each stage can run in parallel. A waiting stage names the earliest unfinished stage and its outstanding clients. Expand a task to see its instruction, linked run, shared result and published revision. Expand **Workflow decisions** for operator actions in reverse chronological order.

For projects with a GitHub repository reference (HTTPS or `git@github.com:owner/repo.git`), **Prepare pull request** appears on a published commit. Choose the base branch, compare the reviewed SHA and edit the local draft. Push the source branch separately if needed. The GitHub form uses the current branch tip, so verify it before submitting. Synaxis sends no title, summary or credentials in the link.

**Download workflow summary** saves a text report with stage progress, client names, published results, commit IDs, recorded usage and troubleshooting guidance. Review published text before sharing. The report does not automatically include prompts, checkout paths or terminal output.

Runtime starts when the server first observed the linked session. An offline run with no confirmed end shows no duration. **Return to inbox** keeps links to the last 32 returned attempts per workflow task. Expand the task to see previous outcomes, checkouts and starting commits. Open an earlier session while the client still reports it. Terminal output and unpublished drafts are never copied into the workflow. Factory and Analytics include prior runs while their links and session history remain available. Check the priced run count before relying on totals, as some providers omit costs and some tasks complete through MCP without a linked session.

## Hand off a committed stage for independent review

1. On a client with [worktree access](../workspace/git.md#inspect-a-repository-and-prepare-parallel-sessions), approve the implementation task and select **Configure run**. Set the working directory to the main repository. Under **Stage workspace**, inspect Git and create a worktree. Choose **Use new worktree** and confirm the launch.
2. Have the implementation agent commit its changes in that checkout. After the session exits, enter a summary in Factory and inspect Git on the review card. **Show committed stage diff** compares the starting commit from a worktree selected under **Stage workspace** with the inspected HEAD. Use **Show tracked diff** separately to see uncommitted changes. **Publish with commit** records the inspected commit and branch with the result. A dirty checkout cannot supply a handoff. **Publish result** continues to publish only the summary.
3. Approve the review stage and configure it on a client with the same repository. If a single prior result has a commit, **New worktree** defaults to that commit. With several sources, select one under **Starting commit**. Verify the commit and destination before creating the checkout. The control plane sends the revision ID. It does not fetch, push, merge or copy repository data. The receiving client must have that commit locally or have a trusted import source configured.
4. Select **Use new worktree** and verify **Required commit** before launching. The client checks the selected directory for that revision and a clean working tree immediately before launch, including after command recovery. Ignored files and submodule contents are outside this check. Manually changing the directory clears the selection. Use a separate checkout for each concurrent task.

### Import a missing commit

To import a missing commit on demand, set the following environment variable on the receiving worker before starting it or installing its service. Use a single line of JSON, with the exact absolute path of each existing destination checkout as a key and a trusted source repository as the value.

```sh
export SYNAXIS_GIT_SOURCES='{"/work/app":"/mnt/team/app.git"}'
```

This requires strict worktree mode. The source can be a bare mirror or another checkout on a local or mounted filesystem. Use canonical paths without symlinks. A read-only mount is sufficient. The source must already contain the published commit. Synaxis does not update the mirror. Creating a stage worktree lets the receiving worker fetch the exact missing revision and its required history using Git's file transport. The dashboard cannot supply a source URL. The worker verifies the object is a commit before creating the new branch. A missing source or revision stops creation. Leave the variable unset to disable imports.

Paths and commit metadata remain operator-only in task listings. The published summary remains visible to the task participants. A handoff records the inspected state of the checkout. Verify commit authorship independently.

## Workflow templates

Use **Duplicate plan** to prepare a new draft from a previous workflow. **Export YAML** downloads the name, client assignments, stage numbers and instructions. Review instructions before sharing because they may contain previously inserted context. **Import YAML** loads a draft and requires you to replace unavailable clients before creation. Run IDs, approvals and execution state stay out of the file.

```yaml
version: 1
name: Review a feature
stages:
  - stage: 1
    client: desk
    instructions: Check the acceptance criteria.
  - stage: 1
    client: lab
    instructions: Review test coverage.
  - stage: 2
    client: desk
    instructions: Summarise the reviewed findings.
```

For a first stage attempt with one-shot options and no required handoff commit, **Retry this stage once after a rate limit** authorizes one additional launch. A nonzero exit with a structured rate-limit diagnostic starts a five-minute delay. The client then has ten minutes to become eligible. The retry keeps the client, prompt, profile, directory, options, timeout and limits. Check for partial edits before enabling it. Missed windows leave the stage failed for manual review. Pausing does not extend the window.

**Pause workflow** blocks approvals, MCP claims, retries and dashboard launches for that plan. In-flight tasks may report results. **Resume workflow** restores the same review gates. **Cancel remaining work** closes unstarted, interrupted and failed stages after confirmation. It leaves assigned work and pending result reviews intact. Use the session stop control separately to end an active process.

Plans and progress are saved on the task board. Its 250-task retention limit applies across workflows and ordinary tasks. Completed groups are evicted together, and active groups retain their earlier results.

## Extending a workflow

Owners can use **Extend workflow** in Factory to add a final stage to an active or completed manual workflow. Existing tasks keep their dependencies and approvals. The new task waits for the previous stage to complete and requires separate approval. Plans support up to 12 tasks. Paused, rejected, cancelled and webhook plans cannot be extended.

For tasks after stage one, enable **Skip unless a dependency publishes a commit** (YAML `requireCommit: true`). All dependencies must complete and at least one must publish a Git handoff. Skipping propagates to dependent tasks. Independent branches continue.

**Repeat plan once** expands a draft of up to six tasks into two editable passes. Each starting task in the second pass waits for every task in the first pass. Within the second pass, custom dependencies point to the corresponding copies. All approvals remain in effect.

[Schedule runs and workflow summaries](scheduling.md) · [Set project budgets](../workspace/projects.md#set-a-spending-target)
