[Manual](../README.md#everyday-use) / Everyday use

# Projects and teams

Import existing projects, define roles and give agents a shared brief.

[Import projects from a client](#import-projects-from-a-client) · [Draft a description](#draft-a-description) · [Manage projects and teams](#manage-projects-and-teams) · [Set a spending target](#set-a-spending-target)

## Import projects from a client

Use matching client and control plane versions. Open **Projects → New project → Import existing projects from a machine** to copy a command, or run the following on an already paired machine. Replace the name and address with the ones used for pairing. The second command creates projects.

```sh
synaxis scan -recursive -dry-run ~/Git
synaxis scan -client desk -server http://control-plane.local:8080 -recursive ~/Git
```

- Without `-recursive`, the command checks only the supplied directory. With it, the command checks the root and nested directories, including nested repositories. It skips symlink entries, harness directories, `.git`, `.synaxis`, `.venv`, `node_modules` and `vendor`.
- Synaxis recognizes `.claude`, `.codex` and `.hermes` directories. These are discovery markers. A directory with several markers becomes one project with a role for each harness using its default profile. Synaxis does not read the contents of these directories. Choose a projects folder rather than your home directory, where machine-wide configuration may also match.
- The preview stays local. An import sends absolute workspace paths, harness names, a short README excerpt when available, the local branch and latest commit hash and subject. Review the preview before sharing metadata with operators. Add `-no-metadata` before the directory to skip README and Git inspection. The scan never contacts a Git remote or runs an AI session.
- The command reuses your saved pairing or `SYNAXIS_KEY` / `SYNAXIS_KEY_FILE`. A client can report folders for its own name only. No operator or MCP key is required. Running the command does not restart the worker.
- Each scan is a single batch. If a directory cannot be read or the batch would exceed the 100-project limit, no projects are added. Scan a smaller subtree. The command exits after reporting added, refreshed and unchanged counts.

> The live import list, newly detected role suggestions and server-side budget notifications require a build newer than v0.11.0.

Keep the import panel open to see new projects from the selected machine as they arrive. If you have started entering a project manually, finish or cancel that draft before opening an import.

Open **Projects** to search by name, folder, branch, machine or harness. **Edit project** lets you rename the project and change profiles or instructions. Rescanning the same client and path refreshes the source preview and detected harnesses while preserving your edits. To use a newly detected harness, open **Edit project → Project instructions and team**, choose the harness under **Team**, review its profile and save. A configuration folder alone does not confirm that the CLI is installed. It does not recreate deleted roles, unarchive projects or delete entries for missing folders. Moving a directory gives it a new identity. **Prepare session** still checks the client’s workspace permissions.

Select a running session in Projects to open its chat or terminal. Synaxis matches the exact client and folder from the scan or a team role. A session can appear in several projects that share a folder. These links do not change spending attribution.

## Draft a description

As the owner, select **Draft description** on a project with an online role that supports structured output. Review and edit the context before choosing a profile. The button starts a normal one-shot CLI session with the role’s model and profile. The prompt asks for one sentence using only the supplied text. The harness runs with its usual permissions and may incur provider charges. Review the suggestion and choose **Save description**. The description is separate from the project goal and shared instructions.

## Manage projects and teams

Open **Projects** to add a goal, repository reference, shared instructions, optional USD target and up to 24 named roles. A role pairs a client with a harness, profile and optional workspace and model. **Prepare session** loads these settings into a launch form. Verify the goal and instructions before sending them. The repository field is a reference only.

**Plan workflow** prepares up to 12 tasks from the team. Verify destinations, role defaults and instructions before creating a workflow. Tasks use paired or MCP-enabled clients. Each instruction must be approved separately. Use **Append project context** to include the project goal and instructions in a task. Project details and role configuration stay on the operator side unless included in task text. Role settings are copied when a workflow is created and prefill dashboard launches. An MCP claim does not configure the receiving harness.

When the goal, repository or shared instructions change, Synaxis keeps the previous five versions of those fields. In **Edit project → Previous project instructions**, choose **Restore into draft** and review before saving. Existing stages retain their instructions.

### Save and reuse notes

Use **Project notes** for handovers and decisions. Import a small plain UTF-8 file or a published task result into an empty note, review it and save. An unedited imported result retains the source workflow, stage, client and published Git commit when available. Editing the text removes that attribution. Download any revision as plain text. Each project keeps up to eight titles and the five latest revisions of each (4,096 bytes per revision). Restoring an older revision creates a new one.

In Factory, **Append note revision** copies that text into one stage’s instructions. Later changes leave that copy intact. The project’s **Workflow decisions** timeline lists decisions from retained stages. Keep secrets out of notes and instructions.

## Set a spending target

Projects are shared operator metadata in `.projects.json` or PostgreSQL. Avoid credentials in all fields. Archiving hides a project from the new-workflow picker and leaves previous workflows intact. Projects and Factory show spending across all retained workflow runs for a project, including earlier attempts. The card warns at 80% and 100% of the budget target. A reported USD amount takes precedence over an estimate for the same run. Check how many runs have prices before relying on a total. Unlinked sessions, expired history and missing prices can leave gaps. Analytics applies its date filters separately. Targets are advisory by default.

### Pause new work

Enable **Block new workflow work at target** to have the server check retained project spending at approval, MCP claim and dashboard task launch. When known costs reach the target, raise the target or disable the setting to admit more work. Existing claims and running processes continue. The check includes linked retries and estimates, excludes missing prices and cannot predict concurrent charges. Removing old history can reduce the total. This setting cannot enforce a provider billing cap. Apply it after all control-plane replicas are upgraded.

### Choose where to receive alerts

Enable **Project budget warnings** in Settings to receive alerts anywhere in the connected dashboard. Each browser remembers the highest threshold shown for the current target. Enabling warnings also checks existing spending. Archived projects are excluded. With background notifications enabled, a hidden tab can send a generic prompt to open Projects without showing project names or amounts. Closing the dashboard stops these browser checks.

For alerts with the dashboard closed, configure the same Pushover or HTTPS webhook destination on every replica. Set a positive budget in **Projects → Edit project**, enable **Send alerts at 80% and 100% of target** and save. This is a shared project setting independent of browser preferences and the spending gate. The server checks retained workflow costs every ten seconds, including estimates. It sends only the highest threshold already crossed when enabled. Changing the target or disabling alerts resets the watch. Archiving pauses it.

Projects shows delivery status and a searchable eight-character project reference. Webhooks receive a JSON object such as `{"event":"project.budget","project":"AbCd1234","threshold":"80"}`. No project name, path or amount is sent. Transient failures get up to three attempts. A replica can reclaim a delivery after 30 seconds. A crash after provider acceptance but before saving the result can cause a duplicate.

[Configure notifications](../operations/notifications.md) · [Plan a workflow](../automation/workflows.md)

## Project files

Open a project and expand **Project files**. Choose **Add file**, check the filename and size, then select **Upload file**. Use **Refresh files** to see updates from another browser. Only owners can access these files. Agents receive neither the contents nor a link. Use a project note for context you want to share.

Each project can hold 16 files of up to 4 MiB each, with a combined limit of 16 MiB. Reusing a name creates a separate file. Archived projects allow downloads only. Open the dashboard in a browser for downloads on Android.

The server stores the files with its other state. Include hidden files when backing up a single server. PostgreSQL backups include the files. Removing a file leaves existing backups untouched.

## Review a public pull request

For a project with a GitHub repository reference, expand **Pull requests** and select **Load open pull requests**. This sends the repository name directly from your browser to GitHub. The browser omits credentials and the referring URL. Leave the panel closed for private repositories.

Select an item to see the current branch, commit, changed files and submitted reviews. Older reviews are labelled. A branch change during loading cancels the preview. Refresh before making a decision. Use **Open full review on GitHub** to check all changes, post comments or approve. Synaxis never submits a review automatically.
