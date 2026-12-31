<script setup>
import EmptyState from './EmptyState.vue'
import { repeatPlan } from './repeatPlan.js'
import PlanMap from './PlanMap.vue'
import { ref, computed, watch } from 'vue'
import { exportFile, Notify } from 'quasar'
const projectID = ref('')
const selectedProject = computed(() =>
  props.projects.find((p) => p.ID === projectID.value),
)
function includeNote(step, note) {
  if (!note) return
  const next = [
    step.Description,
    note.Title + ' · revision ' + note.Version + '\n' + note.Text,
  ]
    .filter(Boolean)
    .join('\n\n')
  if (size(next) > 4096)
    return Notify.create(
      'The note would exceed the 4096-byte instruction limit.',
    )
  step.Description = next
}
function addContext(step) {
  const p = selectedProject.value
  step.Description = [step.Description, p.Goal, p.Instructions]
    .filter(Boolean)
    .join('\n\n')
}
const upload = ref()
async function loadDraft(source) {
  try {
    const { decodePlan } = await import('./workflowPlan.js')
    const plan = decodePlan(source)
    stages.value = plan.stages
    projectID.value = ''
    name.value = plan.name
    preset.value = 'Custom'
    editing.value = true
  } catch {
    Notify.create(
      'Invalid plan. Check YAML version, fields, limits and stage sequence.',
    )
  }
}
async function readPlan(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (file.size > 128 * 1024)
    return Notify.create('Use a YAML plan under 128 KiB.')
  try {
    await loadDraft(await file.text())
  } catch {
    Notify.create('Unable to read workflow file.')
  }
}
async function savePlan(group) {
  const { encodePlan } = await import('./workflowPlan.js')
  const text = encodePlan(group.Name, group.tasks)
  if (exportFile('synaxis-plan.yaml', text, 'application/yaml') !== true)
    Notify.create('Download unavailable.')
}
const fields = ref([])
function editTask(index) {
  const field = fields.value[index]
  field?.focus()
  field?.$el.scrollIntoView({ block: 'center' })
}
function assign(index, client) {
  const step = stages.value[index]
  if (step.To !== client) {
    step.To = client
    step.Role = ''
  }
}
const hasDependencies = computed(() =>
  stages.value.some((s) => s.Needs?.length),
)
function clearDependencies() {
  for (const s of stages.value) s.Needs = []
}
function choices(index) {
  return plan.value.flatMap((s, i) =>
    s.Number < plan.value[index].Number
      ? [{ label: 'Task ' + (i + 1) + ' · ' + s.To, value: i + 1 }]
      : [],
  )
}
function move(i, delta) {
  if (hasDependencies.value)
    return Notify.create('Clear custom dependencies before moving tasks.')
  const target = i + delta
  if (target < 0 || target >= stages.value.length) return
  const a = stages.value[i],
    b = stages.value[target]
  stages.value.splice(i, 1, { ...b, parallel: a.parallel })
  stages.value.splice(target, 1, { ...a, parallel: b.parallel })
}
const props = defineProps({
  projects: Array,
  clients: Array,
  busy: Boolean,
  connected: Boolean,
  workflows: Array,
  selected: String,
})
const emit = defineEmits(['create', 'select', 'control', 'clients'])
const current = computed(() =>
  props.workflows.find((g) => g.ID === props.selected),
)
const active = computed(() =>
  current.value?.tasks.some(
    (t) =>
      !['completed', 'cancelled', 'rejected', 'skipped'].includes(t.Status),
  ),
)
const cancellable = computed(() =>
  current.value?.tasks.some((t) =>
    ['ready', 'pending', 'blocked', 'failed', 'interrupted'].includes(t.Status),
  ),
)
const followUp = ref(''),
  followClient = ref('')
const canExtend = computed(
  () =>
    current.value &&
    !current.value.Hook &&
    !current.value.Paused &&
    current.value.tasks.length < 12 &&
    !current.value.tasks.some((t) =>
      ['cancelled', 'rejected', 'skipped'].includes(t.Status),
    ),
)
watch(
  () => props.selected,
  () => {
    followUp.value = followClient.value = ''
  },
)
const confirmCancel = ref(false)
watch(
  () => props.selected,
  () => (confirmCancel.value = false),
)
function cancelRemaining() {
  confirmCancel.value = false
  emit('control', 'cancel-workflow', props.selected)
}
const templates = {
  'Feature delivery': [
    'Plan the change and acceptance criteria.',
    'Implement the approved plan.',
    'Review the implementation.',
    'Run relevant tests and report failures.',
    'Summarize changes, risks and verification.',
  ],
  'Bug investigation': [
    'Reproduce the reported behavior.',
    'Identify the cause and implement a fix.',
    'Verify the fix and regression coverage.',
  ],
  'Independent review': [
    'Review code quality and correctness.',
    'Check test coverage and edge cases.',
    'Summarize findings and recommendations.',
  ],
  'Pull request review': [
    'Compare changes with the requested scope.',
    'Check compatibility, migration and test coverage.',
    'Prepare review comments with file references.',
  ],
  'Test generation': [
    'Identify untested behavior and edge cases.',
    'Write focused regression tests.',
    'Run the new and existing suites and report coverage gaps.',
  ],
  Documentation: [
    'Identify the audience and verify the current behavior.',
    'Write instructions and examples.',
    'Check examples against the implementation.',
  ],
  'Repository analysis': [
    'Map packages, entry points and dependencies.',
    'Trace a representative request and describe the main risks.',
  ],
  'Dependency maintenance': [
    'Inventory outdated dependencies and changes in requirements.',
    'Update approved dependencies in isolation.',
    'Verify the lockfile, build and tests.',
  ],
  Refactoring: [
    'Define behavior to preserve and add characterization tests.',
    'Implement the proposed refactor.',
    'Compare behavior and report test results.',
  ],
  'Architecture review': [
    'Document constraints and current component boundaries.',
    'Compare alternatives and record the trade-offs.',
  ],
  'Release preparation': [
    'Review the changes and migration requirements.',
    'Verify tests and deployment recipes.',
    'Draft release notes and rollback steps for approval.',
  ],
  Custom: ['', ''],
}
const editing = ref(false),
  name = ref(''),
  preset = ref('Custom'),
  stages = ref([])
function reset(label) {
  preset.value = label
  stages.value = templates[label].map((Description, i) => ({
    To: props.clients[i % props.clients.length] || '',
    Description,
    parallel:
      (label === 'Feature delivery' && i === 3) ||
      (label === 'Independent review' && i === 1),
  }))
}
function edit(project) {
  reset('Custom')
  projectID.value = project?.ID || ''
  name.value = project?.Name || ''
  if (project?.Team?.length) {
    if (project.Team.length > 12)
      Notify.create(
        'Only the first 12 roles fit in this draft. Review the assignments.',
      )
    stages.value = project.Team.slice(0, 12).map((r) => ({
      To: r.Client,
      Role: r.Role,
      Description: r.Role + ' · ' + project.Goal,
      parallel: false,
    }))
    if (stages.value.length === 1)
      stages.value.push({
        To: project.Team[0].Client,
        Description: 'Review the result.',
        parallel: false,
      })
  }
  editing.value = true
}
function duplicate() {
  const group = current.value
  if (!group) return
  projectID.value = props.projects.some(
    (p) => !p.Archived && p.ID === group.ProjectID,
  )
    ? group.ProjectID
    : ''
  name.value = group.Name
  stages.value = group.tasks.map((t, i) => ({
    To: t.To,
    Role: t.Assignment?.Role,
    RequireCommit: t.Workflow.RequireCommit,
    Needs: t.Workflow.Needs?.slice(),
    Description: t.Description,
    parallel: i > 0 && group.tasks[i - 1].Workflow.Number === t.Workflow.Number,
  }))
  preset.value = 'Custom'
  editing.value = true
}
function roleNames(step) {
  return (selectedProject.value?.Team || [])
    .filter((r) => r.Client === step.To)
    .map((r) => r.Role)
}
function saved() {
  followUp.value = followClient.value = ''
  editing.value = false
}
defineExpose({ saved, edit })
const plan = computed(() => {
  let number = 0
  return stages.value.map(
    ({ To, Description, parallel, Needs, RequireCommit }, i) => ({
      Needs,
      To,
      Description,
      Number: !i || !parallel ? ++number : number,
      RequireCommit: number > 1 && !!RequireCommit,
    }),
  )
})
const size = (text) => new TextEncoder().encode(text).length
const valid = computed(
  () =>
    name.value.trim() &&
    size(name.value) <= 100 &&
    stages.value.length >= 2 &&
    plan.value.every(
      (s) =>
        props.clients.includes(s.To) &&
        s.Description.trim() &&
        size(s.Description) <= 4096,
    ),
)
</script>
<template>
  <div>
    <EmptyState
      v-if="!editing && !workflows.length"
      title="No workflows yet"
      :message="
        clients.length
          ? 'Create a workflow to pass work between agents.'
          : 'Connect a client to run your first workflow.'
      "
      :action="clients.length ? 'New workflow' : 'Pair a client'"
      @create="clients.length ? edit() : $emit('clients')"
    />
    <div v-else class="row justify-between items-center">
      <p>Review each handoff before the next client can claim it.</p>
      <q-btn
        v-if="!editing"
        color="primary"
        no-caps
        label="New workflow"
        :disable="!clients.length"
        @click="edit()"
      />
    </div>
    <input
      hidden
      ref="upload"
      type="file"
      accept=".yaml,.yml"
      aria-label="Workflow YAML"
      @change="readPlan"
    />
    <div v-if="editing || workflows.length" class="row q-gutter-sm">
      <q-btn flat dense no-caps label="Import YAML" @click="upload.click()" />
      <q-btn
        v-if="current"
        flat
        dense
        no-caps
        label="Export YAML"
        @click="savePlan(current)"
      />
      <q-btn
        v-if="current"
        flat
        dense
        no-caps
        label="Duplicate plan"
        @click="duplicate"
      />
    </div>
    <p v-if="!clients.length && workflows.length">
      Pair a machine in Clients or register an MCP client to create workflows.
    </p>
    <div v-if="editing" class="editor">
      <q-input
        outlined
        dense
        label="Workflow name"
        v-model="name"
        maxlength="100"
      />
      <q-select
        outlined
        dense
        label="Template"
        :options="Object.keys(templates)"
        :model-value="preset"
        @update:model-value="reset"
      />
      <q-select
        v-if="projects.length"
        v-model="projectID"
        outlined
        dense
        emit-value
        map-options
        label="Project"
        :options="[
          { label: 'No project', value: '' },
          ...projects
            .filter((p) => !p.Archived)
            .map((p) => ({ label: p.Name, value: p.ID })),
        ]"
      />
      <p>
        Include the actual goal and project context in each instruction. Results
        stay visible to you. Add any context you want to share before approving
        the next stage.
      </p>
      <p>
        Tasks normally wait for the full previous stage. Choose specific earlier
        tasks to let branches progress independently. Every newly available task
        still needs approval.
      </p>
      <q-btn
        v-if="hasDependencies"
        flat
        no-caps
        label="Clear custom dependencies"
        @click="clearDependencies"
      />
      <PlanMap
        :plan="plan"
        :clients="clients"
        @swap="move"
        @assign="assign"
        @edit="editTask"
      />
      <div v-for="(step, i) in stages" :key="i" class="step">
        <b>Stage {{ plan[i].Number }} · Task {{ i + 1 }}</b>
        <q-select
          v-if="plan[i].Number > 1"
          dense
          outlined
          multiple
          emit-value
          map-options
          use-chips
          :label="'Dependencies for task ' + (i + 1)"
          hint="Empty waits for the previous stage"
          :options="choices(i)"
          :model-value="step.Needs || []"
          @update:model-value="step.Needs = $event"
        />
        <q-checkbox
          v-if="plan[i].Number > 1"
          :model-value="!!step.RequireCommit"
          @update:model-value="step.RequireCommit = $event"
          label="Skip unless a dependency publishes a commit"
        />
        <q-btn
          v-if="selectedProject"
          flat
          no-caps
          dense
          label="Append project context"
          @click="addContext(step)"
        />
        <q-select
          v-if="selectedProject?.Notes?.length"
          outlined
          dense
          label="Append note revision"
          :model-value="null"
          :options="selectedProject.Notes"
          :option-label="(n) => n.Title + ' · v' + n.Version"
          @update:model-value="includeNote(step, $event)"
        />
        <q-select
          dense
          outlined
          label="Destination client"
          :error="!clients.includes(step.To)"
          error-message="Select an available client"
          hide-bottom-space
          :options="clients"
          :model-value="step.To"
          @update:model-value="assign(i, $event)"
        />
        <q-select
          v-if="roleNames(step).length"
          label="Launch defaults"
          dense
          outlined
          clearable
          :options="roleNames(step)"
          :model-value="roleNames(step).includes(step.Role) ? step.Role : null"
          @update:model-value="(v) => (step.Role = v)"
        />
        <q-input
          outlined
          dense
          autogrow
          label="Instructions"
          :ref="(el) => (fields[i] = el)"
          v-model="step.Description"
          maxlength="4096"
          :error="size(step.Description) > 4096"
          hide-bottom-space
          error-message="Use up to 4096 bytes."
        />
        <q-toggle
          v-if="i > 0"
          :disable="hasDependencies"
          v-model="step.parallel"
          label="Parallel with previous"
        />
        <q-btn
          dense
          flat
          no-caps
          label="Move up"
          :disable="hasDependencies || !i"
          @click="move(i, -1)"
        />
        <q-btn
          dense
          flat
          no-caps
          label="Move down"
          :disable="hasDependencies || i === stages.length - 1"
          @click="move(i, 1)"
        />
        <q-btn
          flat
          no-caps
          label="Remove"
          :disable="hasDependencies || stages.length <= 2"
          @click="stages.splice(i, 1)"
        />
      </div>
      <q-btn
        flat
        no-caps
        label="Add stage"
        :disable="stages.length >= 12"
        @click="
          stages.push({ To: clients[0], Description: '', parallel: false })
        "
      />
      <q-btn
        flat
        no-caps
        label="Repeat plan once"
        :disable="busy || stages.length > 6 || !valid"
        @click="stages = repeatPlan(stages)"
      />
      <q-btn
        color="primary"
        no-caps
        label="Create workflow"
        :disable="busy || !connected || !valid"
        @click="
          emit('create', {
            Action: 'workflow',
            ProjectID: projectID,
            Roles: stages.map((s) =>
              roleNames(s).includes(s.Role) ? s.Role : '',
            ),
            Description: name,
            Stages: plan,
          })
        "
      />
      <q-btn
        flat
        no-caps
        label="Cancel"
        :disable="busy"
        @click="editing = false"
      />
    </div>
    <div v-else class="flows">
      <section v-if="current && active">
        <b>{{ current.Name }} · {{ current.Paused ? 'Paused' : 'Active' }}</b>
        <p>
          Pausing blocks approvals and new claims. Already assigned runs can
          finish and report results.
        </p>
        <q-btn
          no-caps
          outline
          color="primary"
          :disable="busy || !connected"
          :label="current.Paused ? 'Resume workflow' : 'Pause workflow'"
          @click="
            emit(
              'control',
              current.Paused ? 'resume-workflow' : 'pause-workflow',
              selected,
            )
          "
        />
        <q-btn
          v-if="cancellable"
          no-caps
          flat
          :disable="busy || !connected"
          label="Cancel remaining work"
          @click="confirmCancel = true"
        />
        <div v-if="confirmCancel && cancellable">
          <p>
            Close unstarted, interrupted and failed stages? Claimed or
            dispatched work continues and results remain available for review.
          </p>
          <q-btn
            no-caps
            color="negative"
            :disable="busy || !connected"
            label="Confirm cancellation"
            @click="cancelRemaining"
          />
          <q-btn
            no-caps
            flat
            label="Keep workflow"
            @click="confirmCancel = false"
          />
        </div>
      </section>
      <details v-if="canExtend" :key="current.ID">
        <summary>Extend workflow</summary>
        <p>
          Add a task after the last stage. It waits for that stage to finish and
          still requires approval. Previously approved instructions stay
          unchanged.
        </p>
        <q-select
          outlined
          dense
          label="Follow-up client"
          :options="clients"
          v-model="followClient"
        />
        <q-input
          outlined
          dense
          label="Follow-up instructions"
          autogrow
          v-model="followUp"
          :error="size(followUp) > 4096"
          hint="Up to 4096 bytes"
        />
        <q-btn
          color="primary"
          no-caps
          label="Append stage"
          :disable="
            busy ||
            !connected ||
            !followUp.trim() ||
            size(followUp) > 4096 ||
            !clients.includes(followClient)
          "
          @click="
            emit('create', {
              Action: 'append-stage',
              ID: current.ID,
              Version: current.tasks.length,
              To: followClient,
              Description: followUp,
            })
          "
        />
      </details>
      <button
        v-for="group in workflows"
        :key="group.ID"
        :aria-pressed="group.ID === selected"
        @click="emit('select', group.ID)"
      >
        <b>{{ group.Name }}</b> ·
        {{ group.tasks.filter((t) => t.Status === 'completed').length }} /
        {{ group.tasks.length }} completed
        <div class="route">
          <span v-for="t in group.tasks" :key="t.ID"
            >{{ t.Workflow.Number }} · {{ t.To }} · {{ t.Status }}</span
          >
        </div>
      </button>
    </div>
  </div>
</template>
<style scoped>
.flows details {
  padding: 14px;
  background: var(--hd-c-bg);
  border-radius: 12px;
}
.flows summary {
  font-weight: 600;
  cursor: pointer;
  color: var(--hd-c-link);
}
.flows details .q-field {
  margin: 12px 0;
}

.editor,
.flows {
  display: grid;
  gap: 14px;
  margin-top: 16px;
  grid-template-columns: minmax(0, 1fr);
}
.step,
.flows > button {
  border: 1px solid var(--hd-c-divider);
  border-radius: 12px;
  padding: 14px;
}
.step,
.route {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}
.step .q-field {
  flex: 1 1 190px;
  min-width: 0;
}
.flows > button {
  text-align: left;
  background: var(--hd-c-surface);
  font: inherit;
  color: inherit;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.flows > button[aria-pressed='true'] {
  border-color: var(--hd-c-link);
}
.route {
  margin-top: 10px;
}
.route span {
  background: var(--hd-c-pressed);
  padding: 6px 10px;
  border-radius: 8px;
  font-size: 13px;
}
</style>
