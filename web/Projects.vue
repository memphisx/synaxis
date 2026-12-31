<script setup>
import RunVitals from './RunVitals.vue'
import { projectSessions, projectRoleIssue } from './workspaces.js'
import { copyText } from './copy.js'
import WorkspaceIcon from './WorkspaceIcon.vue'
import ProviderAvatar from './ProviderAvatar.vue'
import ProjectDescription from './ProjectDescription.vue'
import EmptyState from './EmptyState.vue'
import { ref, computed } from 'vue'
import PublicPulls from './PublicPulls.vue'
import { githubProject } from './pullRequest.js'
import ProjectFiles from './ProjectFiles.vue'
import ProjectNotes from './ProjectNotes.vue'
import ProjectSpend from './ProjectSpend.vue'
import { Notify } from 'quasar'
const props = defineProps({
  projects: Array,
  budgetChannel: Boolean,
  api: Function,
  owner: Boolean,
  ownerToken: String,
  spend: Map,
  historyError: String,
  workflows: Array,
  nodes: Object,
  connected: Boolean,
  save: Function,
  saveNote: Function,
})
defineEmits(['open-session', 'launch', 'plan', 'inspect'])
const draft = ref(null),
  busy = ref(false),
  archived = ref(false),
  query = ref('')
const clients = computed(() => Object.keys(props.nodes))
const scanClient = ref('')
const importing = ref(false)
const machine = computed(() =>
  clients.value.includes(scanClient.value)
    ? scanClient.value
    : clients.value[0],
)
const priorIDs = ref(new Set())
const blankDraft = ref('')
const imports = computed(() =>
  props.projects.filter(
    (p) =>
      !p.Archived &&
      p.Folder?.Client === machine.value &&
      !priorIDs.value.has(p.ID),
  ),
)
const untouched = computed(
  () => JSON.stringify(draft.value) === blankDraft.value,
)
function openImport(id) {
  if (!untouched.value || busy.value) return
  draft.value = null
  archived.value = false
  query.value = ''
  select(id)
}
const scanCommand = computed(() => {
  const client = machine.value
  return (
    'synaxis scan -client ' +
    client +
    ' -server ' +
    location.origin +
    ' -recursive ~/Git'
  )
})
const visible = computed(() =>
  props.projects.filter(
    (p) =>
      p.Archived === archived.value &&
      [
        p.Name,
        p.Description,
        p.Goal,
        p.Repository,
        p.Folder?.Path,
        p.NotifyBudget ? p.ID.slice(-8) : null,
        p.Folder?.Client,
        p.Folder?.Metadata?.Branch,
        p.Folder?.Metadata?.Summary,
        ...(p.Folder?.Tools || []),
        ...(p.Team || []).map((r) => r.Tool),
      ]
        .join(' ')
        .toLowerCase()
        .includes(query.value.toLowerCase()),
  ),
)
const selected = ref(''),
  detail = ref(false)
const current = computed(
  () => visible.value.find((p) => p.ID === selected.value) || visible.value[0],
)
const running = computed(() =>
  props.connected ? projectSessions(current.value, props.nodes) : [],
)
function select(id) {
  selected.value = id
  detail.value = true
}
function reveal(id) {
  const p = props.projects.find((p) => p.ID === id)
  if (!p) return
  archived.value = p.Archived
  query.value = p.Name
  select(id)
}
defineExpose({ reveal })
function begin(p) {
  importing.value = false
  priorIDs.value = new Set(props.projects.map((row) => row.ID))
  draft.value = p
    ? { ...p, Team: (p.Team || []).map((t) => ({ ...t })) }
    : {
        Name: '',
        Goal: '',
        Instructions: '',
        Repository: '',
        Team: [],
        BudgetUSD: 0,
      }
  blankDraft.value = JSON.stringify(draft.value)
}
const missingTools = computed(() => {
  const folder = draft.value?.Folder
  return (folder?.Tools || []).filter(
    (tool) =>
      !draft.value.Team.some(
        (role) =>
          role.Tool === tool &&
          role.Client === folder.Client &&
          role.WorkDir === folder.Path,
      ),
  )
})
function addDetected(tool) {
  const { Client, Path } = draft.value.Folder
  let Role = tool
  for (
    let i = 2;
    draft.value.Team.some((r) => r.Role.toLowerCase() === Role.toLowerCase());
    i++
  )
    Role = tool + ' ' + i
  draft.value.Team.push({
    Role,
    Tool: tool,
    Client,
    WorkDir: Path,
    Profile: 'default',
    Model: '',
  })
}
function add() {
  draft.value.Team.push({
    Role: '',
    Tool: 'Codex',
    Profile: 'default',
    Client: clients.value[0] || '',
    WorkDir: '',
    Model: '',
  })
}
const size = (s) => new TextEncoder().encode(s).length
const valid = computed(() => {
  const p = draft.value
  return (
    p &&
    p.Name.trim() &&
    size(p.Name) <= 100 &&
    size(p.Description || '') <= 1024 &&
    (p.Goal.trim() || (p.Folder && !p.Goal)) &&
    size(p.Goal) <= 4096 &&
    size(p.Instructions) <= 4096 &&
    size(p.Repository) <= 512 &&
    Number(p.BudgetUSD) >= 0 &&
    (!(p.EnforceBudget || p.NotifyBudget) || Number(p.BudgetUSD) > 0) &&
    Number(p.BudgetUSD) <= 1e9 &&
    p.Team.every(
      (t, i) =>
        t.Role.trim() &&
        size(t.Role) <= 80 &&
        !p.Team.slice(0, i).some(
          (r) => r.Role.toLowerCase() === t.Role.toLowerCase(),
        ) &&
        t.Client &&
        /^[a-zA-Z0-9_-]{1,48}$/.test(t.Profile) &&
        (!t.WorkDir || t.WorkDir.startsWith('/')) &&
        (!t.Model || /^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$/.test(t.Model)),
    )
  )
})
async function submit() {
  if (!valid.value || busy.value) return
  busy.value = true
  try {
    const saved = await props.save({
      ...draft.value,
      Notes: undefined,
      PriorBriefs: undefined,
      BudgetUSD: Number(draft.value.BudgetUSD),
    })
    archived.value = !!draft.value.Archived
    query.value = ''
    select(saved.ID)
    draft.value = null
  } catch {
    Notify.create(
      'Project could not be saved. Check the fields or reopen the latest version.',
    )
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="projects">
    <div class="row items-center justify-between">
      <h1>Projects</h1>
      <q-btn
        v-if="!draft && projects.length"
        no-caps
        color="primary"
        label="New project"
        :disable="!connected"
        @click="begin()"
      />
    </div>
    <section v-if="draft">
      <h2>{{ draft.ID ? 'Edit project' : 'New project' }}</h2>
      <p v-if="draft.Folder" class="folder">
        {{ draft.Folder.Client }} · {{ draft.Folder.Path }}
      </p>
      <div class="role-options" v-if="!draft.ID && clients.length">
        <button :aria-pressed="!importing" @click="importing = false">
          Create manually
        </button>
        <button :aria-pressed="importing" @click="importing = true">
          Import existing projects from a machine
        </button>
      </div>
      <div class="import-help" v-if="importing">
        <p>
          Run this command on the chosen machine. Replace ~/Git with your
          projects folder and use the server address you paired with.
        </p>
        <div class="role-options" v-if="clients.length > 1">
          <button
            v-for="n in clients"
            :key="n"
            :aria-pressed="machine === n"
            @click="scanClient = n"
          >
            {{ n }}
          </button>
        </div>
        <code>{{ scanCommand }}</code>
        <q-btn
          flat
          dense
          no-caps
          label="Copy scan command"
          @click="copyText(scanCommand)"
        />
        <p>
          Synaxis checks for .claude, .codex and .hermes directories. Add
          -dry-run before the path to preview the folder names, README excerpts
          and Git details locally.
        </p>
        <div role="status">
          <template v-if="imports.length">
            <b
              >{{ imports.length }} new
              {{ imports.length === 1 ? 'project' : 'projects' }} from
              {{ machine }}</b
            >
            <div v-if="untouched" class="role-options imported">
              <button
                v-for="item in imports"
                :key="item.ID"
                :disabled="busy"
                @click="openImport(item.ID)"
              >
                Open {{ item.Name }} · {{ item.Folder.Path }}
              </button>
            </div>
            <p v-else>
              Return to Create manually to finish your draft or cancel it to see
              the imported projects.
            </p>
          </template>
        </div>
      </div>
      <div v-else class="manual-project">
        <div class="fields">
          <q-input
            dense
            outlined
            label="Project name"
            maxlength="100"
            v-model="draft.Name"
          />
          <q-input
            dense
            outlined
            label="Repository reference"
            maxlength="512"
            v-model="draft.Repository"
          />
          <q-input
            dense
            outlined
            type="number"
            min="0"
            label="Budget target (USD)"
            v-model="draft.BudgetUSD"
          />
        </div>
        <div
          v-if="
            draft.NotifyBudget || (budgetChannel && Number(draft.BudgetUSD) > 0)
          "
        >
          <q-toggle
            v-model="draft.NotifyBudget"
            label="Send alerts at 80% and 100% of target"
          />
          <p v-if="draft.NotifyBudget">
            {{
              !budgetChannel
                ? 'Delivery paused. Configure Web Push, Pushover or a webhook on the server.'
                : Number(draft.BudgetUSD) > 0
                  ? 'The server sends alerts even when the dashboard is closed. Estimates count toward the target.'
                  : 'Enter a positive target or turn off alerts.'
            }}
          </p>
        </div>
        <q-input
          dense
          outlined
          autogrow
          label="Short description"
          v-model="draft.Description"
          :placeholder="draft.Folder?.Metadata?.Summary"
          :error="size(draft.Description || '') > 1024"
          error-message="Limit the description to 1024 bytes."
          hide-bottom-space
        />
        <details class="setup" :open="!draft.Folder">
          <summary>
            Project instructions and team · {{ draft.Team.length }} roles<span
              v-if="missingTools.length"
            >
              · {{ missingTools.length }} available to add</span
            >
          </summary>
          <div class="setup-fields">
            <q-input
              outlined
              autogrow
              :label="draft.Folder ? 'Project goal (optional)' : 'Project goal'"
              maxlength="4096"
              v-model="draft.Goal"
            />
            <q-input
              outlined
              autogrow
              label="Shared instructions"
              maxlength="4096"
              v-model="draft.Instructions"
            />
            <details v-if="draft.PriorBriefs?.length">
              <summary>Previous project instructions</summary>
              <p>
                Restoring a revision replaces the goal, repository and
                instructions in this draft. Review before saving.
              </p>
              <section v-for="brief in draft.PriorBriefs" :key="brief.Revision">
                <b
                  >Project revision {{ brief.Revision }} ·
                  {{ new Date(brief.At).toLocaleString() }}</b
                >
                <p>{{ brief.Repository }}</p>
                <p>{{ brief.Goal }}</p>
                <p style="white-space: pre-wrap">{{ brief.Instructions }}</p>
                <q-btn
                  no-caps
                  flat
                  label="Restore into draft"
                  @click="
                    Object.assign(draft, {
                      Goal: brief.Goal,
                      Instructions: brief.Instructions,
                      Repository: brief.Repository,
                    })
                  "
                />
              </section>
            </details>
            <q-toggle
              label="Block new workflow work at target"
              v-model="draft.EnforceBudget"
            />
            <p v-if="draft.EnforceBudget">
              Enter a positive USD target. At the target, approvals, task claims
              and launches pause. Running work continues. Missing prices and
              expired history can leave gaps.
            </p>
            <p>
              Visible to operators. Keep secrets out of project text. Archiving
              leaves existing workflows active.
            </p>
            <h2>Team</h2>
            <div v-if="missingTools.length" class="role-options">
              <span>Detected in {{ draft.Folder.Path }}</span>
              <button
                v-for="tool in missingTools"
                :key="tool"
                :disabled="draft.Team.length >= 24"
                @click="addDetected(tool)"
              >
                Add {{ tool }}
              </button>
            </div>
            <div v-for="(role, i) in draft.Team" :key="i" class="fields member">
              <q-input
                dense
                outlined
                v-model="role.Role"
                maxlength="80"
                label="Role"
              />
              <div class="role-options">
                <small>Machine</small
                ><button
                  v-for="n in clients"
                  :key="n"
                  :aria-pressed="role.Client === n"
                  @click="role.Client = n"
                >
                  {{ n }}</button
                ><span v-if="role.Client && !clients.includes(role.Client)"
                  >{{ role.Client }} · Offline</span
                >
              </div>
              <div class="role-options">
                <small>Harness</small
                ><button
                  v-for="t in ['Codex', 'Claude Code', 'Hermes']"
                  :key="t"
                  :aria-pressed="role.Tool === t"
                  @click="role.Tool = t"
                >
                  {{ t }}
                </button>
              </div>
              <q-input
                dense
                outlined
                v-model="role.Profile"
                maxlength="48"
                label="Profile"
              />
              <q-input
                dense
                outlined
                v-model="role.Model"
                maxlength="128"
                label="Model override"
              />
              <q-input
                dense
                outlined
                v-model="role.WorkDir"
                label="Working directory"
              />
              <q-btn
                flat
                no-caps
                label="Remove role"
                @click="draft.Team.splice(i, 1)"
              />
            </div>
            <q-btn
              flat
              color="primary"
              no-caps
              label="Add role"
              :disable="draft.Team.length >= 24 || !clients.length"
              @click="add"
            />
          </div>
        </details>
        <q-toggle v-if="draft.ID" label="Archived" v-model="draft.Archived" />
        <p v-if="!valid && !untouched">
          Check the project name{{ draft.Folder ? '' : ' and goal' }}. Each role
          needs a unique name, machine and valid profile.
        </p>
      </div>
      <div class="row q-gutter-sm">
        <q-btn
          v-if="!importing"
          no-caps
          color="primary"
          label="Save project"
          :loading="busy"
          :disable="!connected || !valid"
          @click="submit"
        />
        <q-btn
          flat
          no-caps
          label="Cancel"
          :disable="busy"
          @click="draft = null"
        />
      </div>
    </section>
    <EmptyState
      v-else-if="!projects.length"
      title="No projects yet"
      message="Create a project to group workflows, notes and team roles."
      action="New project"
      :disabled="!connected"
      @create="begin()"
    />
    <div v-else class="browser" :class="{ showing: detail && current }">
      <div class="library surface">
        <div class="search-projects">
          <q-input
            class="col"
            dense
            outlined
            label="Find projects"
            v-model="query"
          />
          <q-toggle label="Archived" v-model="archived" />
        </div>
        <p v-if="!visible.length">No projects match these filters.</p>
        <button
          class="project-row"
          v-for="p in visible"
          :key="p.ID"
          :aria-pressed="p === current"
          @click="select(p.ID)"
        >
          <WorkspaceIcon art="files" :size="34" color="#178b91" />
          <span
            ><strong>{{ p.Name }}</strong
            ><span
              >{{ p.Folder?.Client || p.Repository || p.Goal
              }}<template v-if="p.Folder?.Metadata?.Branch">
                · {{ p.Folder.Metadata.Branch }}</template
              ></span
            ></span
          >
          <span class="marks"
            ><ProviderAvatar
              v-for="t in [...new Set((p.Team || []).map((r) => r.Tool))]"
              :key="t"
              :tool="t"
              :size="22"
          /></span>
        </button>
      </div>
      <div v-if="current" class="detail">
        <q-btn
          flat
          dense
          no-caps
          class="back"
          label="Back to projects"
          @click="detail = false"
        />
        <section v-for="p in [current]" :key="p.ID">
          <div class="row items-center justify-between">
            <h2>{{ p.Name }}</h2>
            <q-btn dense flat no-caps label="Edit project" @click="begin(p)" />
          </div>
          <div class="folder" v-if="p.Folder">
            {{ p.Folder.Client }} · {{ p.Folder.Path }}
          </div>
          <div v-if="p.Repository">{{ p.Repository }}</div>
          <p v-if="p.Description || p.Folder?.Metadata?.Summary">
            {{ p.Description || p.Folder.Metadata.Summary }}
          </p>
          <div
            v-if="p.Folder?.Metadata?.Commit || p.Folder?.Metadata?.Branch"
            class="git"
          >
            <strong>{{ p.Folder.Metadata.Branch || 'Detached HEAD' }}</strong>
            <code>{{ p.Folder.Metadata.Commit }}</code>
            {{ p.Folder.Metadata.Subject }}
          </div>
          <div v-if="running.length">
            <b>Active sessions in project folders</b>
            <button
              type="button"
              class="project-session"
              v-for="{ client, session, title } in running"
              :key="client + '/' + session.ID"
              @click="$emit('open-session', client, session.ID)"
            >
              <ProviderAvatar :tool="session.Tool" :size="30" />
              <span class="session-title"
                >{{ title
                }}<span
                  >{{ client }} · {{ session.Profile }} ·
                  {{ session.WorkDir }}</span
                ></span
              >
              <RunVitals :cpu="session.CPU" :memory="session.RSS / 1024" />
            </button>
          </div>
          <ProjectDescription
            v-if="owner && !p.Archived"
            :project="p"
            :nodes="nodes"
            :api="api"
            :save="save"
            :connected="connected"
          />
          <p v-if="p.Goal"><b>Goal</b> · {{ p.Goal }}</p>
          <ProjectSpend :total="spend.get(p.ID)" :error="historyError" />
          <div v-if="p.NotifyBudget" class="folder">
            Budget alerts · {{ p.ID.slice(-8) }} ·
            {{
              p.Archived || !budgetChannel
                ? 'Paused'
                : p.BudgetAlert
                  ? p.BudgetAlert.Level + '% ' + p.BudgetAlert.Status
                  : 'Watching for 80%'
            }}
          </div>
          <PublicPulls
            v-if="githubProject(p.Repository)"
            :key="p.Repository"
            :repository="p.Repository"
          />
          <ProjectFiles
            v-if="ownerToken"
            :key="p.ID"
            :project="p"
            :token="ownerToken"
            :connected="connected"
          />
          <ProjectNotes
            :project="p"
            :flows="workflows.filter((w) => w.ProjectID === p.ID)"
            :save="saveNote"
            :connected="connected"
          />
          <details v-if="p.Instructions">
            <summary>Shared instructions</summary>
            <p>{{ p.Instructions }}</p>
          </details>
          <div
            v-for="role in p.Team"
            class="member row items-center justify-between"
            :key="role.Role"
          >
            <div class="role-info">
              <ProviderAvatar :tool="role.Tool" :size="30" />
              <div>
                <b>{{ role.Role }}</b
                ><span
                  >{{ role.Client }} ·
                  {{ role.Tool === role.Role ? '' : role.Tool + ' / '
                  }}{{ role.Profile }}</span
                >
                <span v-if="projectRoleIssue(role, nodes[role.Client])">{{
                  projectRoleIssue(role, nodes[role.Client])
                }}</span
                ><span v-if="role.WorkDir && role.WorkDir !== p.Folder?.Path">{{
                  role.WorkDir
                }}</span>
              </div>
            </div>
            <q-btn
              flat
              no-caps
              color="primary"
              label="Prepare session"
              :disable="
                p.Archived ||
                !connected ||
                !!projectRoleIssue(role, nodes[role.Client])
              "
              @click="$emit('launch', role, p)"
            />
          </div>
          <div class="row q-gutter-sm">
            <q-btn
              v-if="!p.Archived"
              outline
              no-caps
              label="Plan workflow"
              color="primary"
              @click="$emit('plan', p)"
            />
            <q-btn
              v-for="flow in workflows.filter((w) => w.ProjectID === p.ID)"
              :key="flow.ID"
              flat
              no-caps
              :label="
                flow.Name +
                ' · ' +
                flow.tasks.filter((t) => t.Status === 'completed').length +
                '/' +
                flow.tasks.length
              "
              @click="$emit('inspect', flow.ID)"
            />
          </div>
        </section>
      </div>
    </div>
  </div>
</template>
<style scoped>
.folder {
  overflow-wrap: anywhere;
  color: var(--muted);
}
.projects {
  container-type: inline-size;
  min-width: 0;
  width: 100%;
  overflow-wrap: anywhere;
  margin: 0;
}
section {
  display: grid;
  gap: 12px;
  margin: 10px 0;
  padding: 14px;
  border: 1px solid var(--hd-c-divider);
  background: var(--hd-c-surface);
  border-radius: 16px;
}
.fields {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
}
.member {
  padding: 14px 0;
  border-top: 1px solid var(--hd-c-divider);
}
h2 {
  font: 600 20px/1.4 var(--hd-font-family-base);
  margin: 0;
}
p {
  white-space: pre-wrap;
}
summary {
  cursor: pointer;
  color: var(--hd-c-link);
}
.browser {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  gap: 14px;
  align-items: start;
  margin-top: 12px;
}
.library {
  padding: 0;
  overflow: auto;
  max-height: calc(100dvh - 150px);
}
.search-projects,
.project-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
}
.library p {
  padding: 10px;
}
.project-row,
.role-options button {
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  border: none;
}
.project-row {
  width: 100%;
  border-top: 1px solid var(--line);
  text-align: left;
}
.project-row:hover,
.role-options button:hover {
  background: var(--tint);
}
.project-row[aria-pressed='true'],
.role-options button[aria-pressed='true'] {
  box-shadow: inset 3px 0 var(--hd-c-link);
  background: color-mix(in srgb, var(--hd-c-link) 10%, transparent);
}
.project-row > span:nth-child(2) {
  flex: 1;
  min-width: 0;
}
.project-row > span:nth-child(2) > * {
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
  display: block;
}
.project-row > span:nth-child(2) > span,
.folder {
  color: var(--muted);
  font-size: 13px;
}
.marks,
.role-options {
  display: flex;
  gap: 5px;
  align-items: center;
  flex-wrap: wrap;
}
.role-options button {
  padding: 6px 9px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
.detail section,
.detail p,
.projects h1,
.projects h2 {
  margin: 0;
}
.detail section {
  grid-template-columns: minmax(0, 1fr);
}
.detail h2 {
  font-size: 20px;
}
.project-session {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  width: 100%;
  text-align: left;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--line);
  color: inherit;
  cursor: pointer;
  padding: 8px 0;
  font: inherit;
}
.session-title {
  flex: 1 1 180px;
  min-width: 0;
  color: var(--q-primary);
  overflow-wrap: anywhere;
}
.session-title > span {
  font-size: 12px;
  display: block;
  color: var(--muted);
}
.project-session:hover .session-title {
  text-decoration: underline;
}
.detail .member {
  padding: 9px 0 0;
  gap: 6px;
}
.detail .member .q-btn {
  padding-inline: 5px;
}
.role-info {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1;
}
.role-info > div {
  min-width: 0;
}
.role-info > div > span {
  display: block;
  color: var(--muted);
  font-size: 13px;
}
.import-help,
.setup {
  border-top: 1px solid var(--line);
  padding-top: 10px;
}
.manual-project,
.setup-fields {
  display: grid;
  gap: 10px;
  grid-template-columns: minmax(0, 1fr);
  margin-top: 10px;
}
.setup-fields p,
.import-help p {
  margin: 5px 0;
}
.imported {
  max-height: 30vh;
  overflow: auto;
}
.imported button {
  max-width: 100%;
  text-align: left;
}
.imported button,
.import-help code,
.role-options span {
  overflow-wrap: anywhere;
}
.import-help code {
  display: block;
  color: var(--hd-c-link);
  background: var(--tint);
  padding: 10px;
  border-radius: 8px;
  margin-top: 8px;
}
.fields.member {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  align-items: center;
}
.fields.member .role-options {
  grid-column: 1/-1;
}
.fields.member .role-options small {
  width: 85px;
}
.fields.member .q-field:nth-child(6) {
  grid-column: span 2;
}
@container (max-width:740px) {
  .fields.member {
    grid-template-columns: minmax(0, 1fr);
  }
  .fields.member .q-field:nth-child(6) {
    grid-column: 1;
  }
  .fields.member .role-options small {
    width: 100%;
  }
}
.detail section > .q-btn {
  justify-self: start;
}
.git {
  background: var(--tint);
  padding: 9px;
  border-radius: 8px;
  font-size: 14px;
}
.git code {
  color: var(--hd-c-link);
  margin-inline: 8px;
}
.back {
  display: none;
}
@container (max-width:760px) {
  .browser {
    display: block;
  }
  .library {
    max-height: none;
  }
  .showing .library,
  .browser:not(.showing) .detail {
    display: none;
  }
  .back {
    display: inline-flex;
    margin-bottom: 10px;
  }
}
</style>
