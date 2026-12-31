<script setup>
import PullRequest from './PullRequest.vue'
import { ref, computed, watch, nextTick } from 'vue'
import { tracksBudget } from './notificationRoutes.js'
import { notificationBatch } from './notificationBatch.js'
import { alertsAllowed } from './quietHours.js'
import { preferences, backgroundAlert } from './preferences.js'
import PermissionCard from './PermissionCard.vue'
import { projectSpend, budgetAlerts } from './projectSpend.js'
import ProjectSpend from './ProjectSpend.vue'
import Projects from './Projects.vue'
import WorkflowOperations from './WorkflowOperations.vue'
import ScheduleRun from './ScheduleRun.vue'
import Factory from './Factory.vue'
import WorkspaceGit from './WorkspaceGit.vue'
import { inboxItems } from './inbox.js'
import { Notify } from 'quasar'
const props = defineProps({
  rows: Array,
  historyError: String,
  historyReady: Boolean,
  page: String,
  api: Function,
  operatorKey: String,
  role: String,
  connected: Boolean,
  nodes: Object,
})
const emit = defineEmits(['inspect', 'navigate', 'launch-role'])
const projects = ref([])
async function saveNote(body) {
  await request(body)
  await refresh()
}
async function saveProject(Project) {
  await request({ Action: 'project', Project })
  await refresh()
}
async function showWorkflow(id, project) {
  selectedFlow.value = id
  emit('navigate', 'Factory')
  await nextTick()
  if (project) factory.value?.edit(project)
}
const results = ref({})
const tasks = ref([]),
  clients = ref([]),
  to = ref(''),
  description = ref(''),
  error = ref(''),
  busy = ref(false)
const scheduling = ref(false)
async function scheduleRun(Schedule, Runs, IntervalMinutes) {
  if (busy.value || !scheduling.value) return
  busy.value = true
  try {
    await request({
      Action: Runs > 1 ? 'schedule-series' : 'schedule',
      Runs,
      IntervalMinutes,
      Schedule,
      To: to.value,
      Description: description.value,
    })
    description.value = ''
    scheduling.value = false
    Notify.create(Runs > 1 ? Runs + ' runs scheduled' : 'Run scheduled')
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
const oversized = computed(
  () => new TextEncoder().encode(description.value).length > 4096,
)
const inbox = computed(() =>
  inboxItems(tasks.value, props.nodes, props.connected),
)
const read = ref(new Set())
try {
  const saved = JSON.parse(localStorage.getItem('synaxis.read') || '[]')
  if (Array.isArray(saved)) read.value = new Set(saved)
} catch {}
function mark(keys, seen = true) {
  for (const key of keys)
    if (seen) read.value.add(key)
    else read.value.delete(key)
  const recent = [...read.value].slice(-1000)
  read.value = new Set(recent)
  try {
    localStorage.setItem('synaxis.read', JSON.stringify(recent))
  } catch {}
}
const pending = computed(
  () => inbox.value.filter((i) => !read.value.has(i.key)).length,
)
const filter = ref('All'),
  search = ref(''),
  unread = ref(false)
const requests = computed(() =>
  Object.values(props.nodes).flatMap((n) =>
    (n.Sessions || []).filter((s) => s.Permission).map((s) => ({ n, s })),
  ),
)
const decisionCount = computed(
  () =>
    tasks.value.filter(actionable).length +
    requests.value.filter(({ n }) => n.Online).length,
)
const approvals = computed(() => props.page === 'Approvals')
const decided = ref(false)
const actionable = (t) => ['question', 'pending', 'review'].includes(t.Status)
const isInbox = computed(() => props.page === 'Inbox')
const supervision = computed(() => props.page === 'Supervision')
const factory = ref()
const selectedFlow = ref('')
const instructions = ref({})
function preceding(task) {
  return tasks.value.filter(
    (t) =>
      t.Workflow?.ID === task.Workflow.ID &&
      (task.Workflow.Needs?.length
        ? task.Workflow.Needs.includes(t.Workflow.Index)
        : t.Workflow.Number === task.Workflow.Number - 1) &&
      t.Status === 'completed' &&
      t.Result,
  )
}
function includeResult(task, previous) {
  const text =
    (instructions.value[task.ID] ?? task.Description) +
    '\n\nPrior result from ' +
    previous.To +
    ':\n' +
    previous.Result
  if (new TextEncoder().encode(text).length > 4096) {
    Notify.create(
      'Result would exceed 4096 bytes. Add a shorter summary instead.',
    )
    return
  }
  instructions.value[task.ID] = text
}
function tooLong(task) {
  return (
    new TextEncoder().encode(instructions.value[task.ID] ?? task.Description)
      .length > 4096
  )
}
const spend = computed(() =>
  projectSpend(projects.value, tasks.value, props.rows),
)
const boardReady = ref(false)
const warningKey = 'synaxis.budgetWarnings'
let seenWarnings = new Map()
let persistWarnings = true
watch(
  () =>
    tracksBudget(preferences) &&
    props.connected &&
    boardReady.value &&
    props.historyReady &&
    spend.value,
  (totals) => {
    if (!totals) return
    try {
      if (persistWarnings)
        seenWarnings = new Map(
          JSON.parse(localStorage.getItem(warningKey) || '[]'),
        )
    } catch {}
    const { alerts, seen } = budgetAlerts(projects.value, totals, seenWarnings)
    const encoded = JSON.stringify([...seen])
    if (encoded !== JSON.stringify([...seenWarnings])) {
      seenWarnings = seen
      try {
        localStorage.setItem(warningKey, encoded)
      } catch {
        persistWarnings = false
      }
    }
    if (!alerts.length || !alertsAllowed(preferences)) return
    backgroundAlert('budgets')
    if (!preferences.budgets) return
    const single = alerts.length === 1
    Notify.create({
      message: single
        ? alerts[0].message
        : alerts.length + ' projects have budget warnings',
      timeout: 8000,
      actions: [
        {
          label: single ? 'Review project' : 'Review projects',
          handler: () =>
            single ? showProject(alerts[0].id) : emit('navigate', 'Projects'),
        },
      ],
    })
  },
)
const workflows = computed(() => {
  const groups = new Map()
  for (const task of tasks.value) {
    const w = task.Workflow
    if (!w) continue
    if (!groups.has(w.ID)) groups.set(w.ID, { ...w, tasks: [] })
    groups.get(w.ID).tasks.push(task)
  }
  return [...groups.values()]
})
const flow = computed(
  () =>
    workflows.value.find((w) => w.ID === selectedFlow.value) ||
    workflows.value[0],
)
async function createWorkflow(command) {
  busy.value = true
  try {
    const result = await request(command)
    selectedFlow.value = result.ID
    factory.value?.saved()
    await refresh()
  } catch (e) {
    Notify.create(e.message)
  } finally {
    busy.value = false
  }
}
const items = computed(() =>
  isInbox.value
    ? inbox.value
    : tasks.value
        .filter((t) =>
          approvals.value
            ? decided.value
              ? t.Decisions?.length
              : actionable(t)
            : props.page === 'Factory'
              ? t.Workflow && t.Workflow.ID === flow.value?.ID
              : !t.Workflow && Boolean(t.Supervisor) === supervision.value,
        )
        .map((task) => ({
          key: task.ID,
          kind: task.Status,
          updated: task.Updated,
          task,
        }))
        .sort((a, b) =>
          props.page === 'Factory'
            ? a.task.Workflow.Number - b.task.Workflow.Number
            : Date.parse(b.updated) - Date.parse(a.updated),
        ),
)
const filters = computed(() => [
  'All',
  ...new Set(items.value.map((i) => i.kind)),
])
const visible = computed(() =>
  items.value.filter((i) => {
    if (filter.value !== 'All' && filter.value !== i.kind) return false
    if (isInbox.value && unread.value && read.value.has(i.key)) return false
    const t = i.task
    return [
      i.kind,
      i.client,
      i.session?.Tool,
      i.session?.Profile,
      t?.To,
      t?.From,
      t?.Description,
      t?.Result,
      t?.Messages?.map((m) => m.Text).join(' '),
      t?.Choices?.join(' '),
      t?.Supervisor?.Source,
      t?.Workflow?.Name,
      t?.ID,
    ]
      .join(' ')
      .toLowerCase()
      .includes(search.value.trim().toLowerCase())
  }),
)
watch(
  () => props.page,
  () => {
    decided.value = false
    filter.value = 'All'
    search.value = ''
    unread.value = false
  },
)
watch(filters, (list) => {
  if (!list.includes(filter.value)) filter.value = 'All'
})
const runningSources = computed(() =>
  Object.values(props.nodes)
    .filter((n) => n.Online)
    .flatMap((n) =>
      (n.Sessions || [])
        .filter((s) => s.Status === 'running')
        .map((s) => ({
          name: n.Name,
          id: s.ID,
          label:
            n.Name +
            ' · ' +
            s.Tool +
            ' / ' +
            s.Profile +
            ' · ' +
            s.ID.slice(-8),
        })),
    ),
)
async function acknowledge(item) {
  busy.value = true
  try {
    await props.api({
      Action: 'acknowledge',
      Node: item.client,
      ID: item.session.ID,
      QuietSince: item.updated,
    })
  } catch (e) {
    Notify.create(e.message)
  } finally {
    busy.value = false
  }
}
const panel = ref(),
  source = ref(null),
  destination = ref(''),
  harness = ref(''),
  profile = ref('default'),
  notes = ref(''),
  onQuiet = ref(false),
  onProviderIssue = ref(false),
  onPermission = ref(false),
  reviewMinutes = ref(''),
  failuresOnly = ref(true)
const validReviewTime = computed(
  () =>
    !reviewMinutes.value ||
    (props.nodes[destination.value]?.CanTimeRuns &&
      /^[1-9][0-9]*$/.test(reviewMinutes.value) &&
      Number(reviewMinutes.value) <= 10080),
)
const candidates = computed(() =>
  clients.value.filter(
    (c) =>
      c !== source.value?.name &&
      props.nodes[c]?.Online &&
      props.nodes[c].TaskTools?.length,
  ),
)
const available = computed(() =>
  (props.nodes[destination.value]?.TaskTools || []).filter(
    (t) => t !== 'Shell',
  ),
)
watch(destination, () => {
  harness.value = available.value[0] || ''
  reviewMinutes.value = ''
})
const running = computed(
  () =>
    props.nodes[source.value?.name]?.Online &&
    props.nodes[source.value?.name]?.Sessions?.some(
      (s) => s.ID === source.value.id && s.Status === 'running',
    ),
)
const existing = computed(() =>
  tasks.value.find(
    (t) =>
      t.Supervisor &&
      t.Supervisor.Source === source.value?.name &&
      t.Supervisor.Session === source.value?.id &&
      t.Status !== 'cancelled',
  ),
)
async function configure(name, id) {
  source.value = { name, id }

  await refresh()
  destination.value = candidates.value[0] || ''
  harness.value = available.value[0] || ''
  notes.value = ''
  profile.value = 'default'
  failuresOnly.value = true
  onProviderIssue.value = onPermission.value = onQuiet.value = false
  reviewMinutes.value = ''
  await nextTick()
  panel.value?.scrollIntoView()
}
const projectList = ref()
async function showProject(id) {
  emit('navigate', 'Projects')
  await nextTick()
  projectList.value?.reveal(id)
}
defineExpose({
  inbox,
  configure,
  decisionCount,
  pending,
  tasks,
  projects,
  workflows,
  showWorkflow,
  showProject,
})
async function supervise() {
  busy.value = true
  try {
    const response = await fetch('/api', {
      method: 'POST',
      headers: {
        Authorization: 'Bearer ' + props.operatorKey,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        Action: 'supervise',
        Node: source.value.name,
        ID: source.value.id,
        Supervisor: {
          Destination: destination.value,
          Tool: harness.value,
          Profile: profile.value,
          Notes: notes.value,
          FailuresOnly: failuresOnly.value,
          OnProviderIssue: onProviderIssue.value,
          OnQuiet: onQuiet.value,
          OnPermission: onPermission.value,
          TimeoutMinutes: Number(reviewMinutes.value),
        },
      }),
    })
    if (!response.ok)
      throw Error(
        'Unable to start supervision. Check the source session and destination.',
      )
    source.value = null
    Notify.create('Supervisor scheduled')
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
function followUp(task) {
  emit('navigate', 'Delegations')
  to.value = clients.value.includes(task.Supervisor.Source)
    ? task.Supervisor.Source
    : task.To
  description.value = task.Result
  if (new TextEncoder().encode(task.Result).length > 4096)
    Notify.create('Shorten the review to 4096 bytes before assigning it.')
  panel.value?.scrollIntoView()
}
async function request(body, signal) {
  const response = await fetch('/tasks', {
    method: 'POST',
    headers: {
      Authorization: 'Bearer ' + props.operatorKey,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
    signal,
  })
  if (!response.ok)
    throw Error(
      response.status === 403
        ? 'Your account cannot perform this action.'
        : response.status === 409
          ? 'Task changed or board full. Refresh and try again.'
          : 'Unable to update delegations.',
    )
  return response.status === 204 ? null : response.json()
}
let last = 0,
  revision = ''
async function refresh(signal) {
  const seq = ++last
  try {
    const data = await request({ Action: 'list', Revision: revision }, signal)
    if (seq !== last || signal?.aborted) return
    error.value = ''
    boardReady.value = true
    if (!data) return
    const initial = !revision
    revision = data.Revision
    if (!initial && preferences.tasks) {
      const notices = notificationBatch(preferences)
      const previous = new Map(
        tasks.value.map((task) => [task.ID, task.Status]),
      )
      for (const t of data.Tasks) {
        if (
          t.Status === 'claimed' &&
          t.Messages?.at(-1)?.From &&
          t.Messages.at(-1).At !==
            tasks.value.find((old) => old.ID === t.ID)?.Messages?.at(-1)?.At
        )
          notices.add('tasks', t.Messages.at(-1).From + ' posted a task update')
        if (t.Status === previous.get(t.ID)) continue
        if (t.Status === 'question')
          notices.add('tasks', t.From + ' needs your input')
        if (!t.Supervisor) continue
        if (t.Status === 'review')
          notices.add('tasks', 'Supervisor on ' + t.To + ' is ready for review')
        if (['interrupted', 'failed'].includes(t.Status))
          notices.add('tasks', 'Supervisor on ' + t.To + ' · ' + t.Status)
      }
      notices.flush(Notify.create, backgroundAlert, (page) =>
        emit('navigate', page),
      )
    }
    if (
      !initial &&
      preferences.background &&
      preferences.tasksBackground &&
      alertsAllowed(preferences)
    ) {
      const known = new Set(
        inboxItems(tasks.value, {}, false).map((i) => i.key),
      )
      if (inboxItems(data.Tasks, {}, false).some((i) => !known.has(i.key)))
        backgroundAlert('tasks')
    }
    clients.value = data.Clients
    projects.value = data.Projects || []
    tasks.value = data.Tasks
  } catch (e) {
    if (!signal?.aborted) error.value = e.message
  }
}
watch(
  () => props.connected,
  (active, _, cleanup) => {
    boardReady.value = false
    if (!active) return
    const controller = new AbortController()
    let timer
    async function poll() {
      await refresh(controller.signal)
      if (!controller.signal.aborted) timer = setTimeout(poll, 5000)
    }
    poll()
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
  },
  { immediate: true },
)
async function publishStage(task, requestID) {
  if (busy.value) return
  busy.value = true
  try {
    await props.api({
      Action: 'publish-stage',
      Node: task.To,
      TaskID: task.ID,
      ID: task.SessionID,
      RequestID: requestID,
      Input: results.value[task.SessionID],
    })
    delete results.value[task.SessionID]
  } catch {
    Notify.create(
      'Could not publish. Refresh Git and check the stage before retrying.',
    )
  } finally {
    await refresh()
    busy.value = false
  }
}
const taskNotes = ref({})
function validNote(id) {
  const value = taskNotes.value[id]?.trim()
  return value && new TextEncoder().encode(value).length <= 2048
}
async function postNote(id) {
  if (busy.value || !validNote(id)) return
  busy.value = true
  try {
    await request({
      Action: 'message',
      ID: id,
      Description: taskNotes.value[id].trim(),
    })
    delete taskNotes.value[id]
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
async function change(Action, ID, SessionID) {
  busy.value = true
  try {
    await request(
      Action === 'propose'
        ? { Action, To: to.value, Description: description.value }
        : {
            Action,
            ID,
            SessionID,
            Description:
              Action === 'approve' ? instructions.value[ID] : undefined,
            Result:
              Action === 'answer'
                ? results.value[ID]
                : Action === 'publish'
                  ? results.value[SessionID]
                  : undefined,
          },
    )
    if (Action === 'propose') description.value = ''
    if (SessionID) delete results.value[SessionID]
    if (ID) {
      delete results.value[ID]
      delete instructions.value[ID]
    }
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
</script>
<template>
  <Projects
    ref="projectList"
    :spend="spend"
    :history-error="historyError"
    v-if="page === 'Projects'"
    :projects="projects"
    :save="saveProject"
    :save-note="saveNote"
    :nodes="nodes"
    :connected="connected"
    :workflows="workflows"
    @plan="(p) => showWorkflow('', p)"
    @inspect="showWorkflow"
    @launch="(role, p) => emit('launch-role', role, p)"
  />
  <section v-else ref="panel" class="delegations">
    <div class="row items-center justify-between">
      <h1>{{ page }}</h1>
      <q-btn
        v-if="isInbox"
        flat
        no-caps
        :label="'Mark visible read'"
        :disable="!visible.some((i) => !read.has(i.key))"
        @click="mark(visible.map((i) => i.key))"
      />
    </div>
    <template v-if="approvals">
      <p>
        Review agent questions, delegation requests and results. Replies go to
        the requesting agent. Never include credentials.
      </p>
      <q-toggle v-model="decided" label="Decision history" />
      <template v-if="!decided">
        <PermissionCard
          v-for="{ n, s } in requests"
          :key="s.Permission.ID"
          :session="s"
          :client="n.Name"
          :online="connected && n.Online"
          :api="api"
        />
      </template>
    </template>
    <Factory
      v-if="page === 'Factory'"
      ref="factory"
      :projects="projects"
      :clients="clients"
      :connected="connected"
      :busy="busy"
      :workflows="workflows"
      :selected="flow?.ID"
      @create="createWorkflow"
      @control="change"
      @select="selectedFlow = $event"
    />
    <ProjectSpend
      v-if="page === 'Factory' && flow?.ProjectID"
      :total="spend.get(flow.ProjectID)"
      :error="historyError"
    />
    <WorkflowOperations
      v-if="page === 'Factory' && flow"
      :key="flow.ID"
      :flow="flow"
      :nodes="nodes"
      @inspect="emit('inspect', $event, false)"
      :rows="historyError ? [] : rows"
      :error="historyError"
    />
    <div class="assign">
      <q-input dense outlined v-model="search" label="Search" />
      <q-select
        dense
        outlined
        v-model="filter"
        :options="filters"
        :label="isInbox ? 'Type' : 'Status'"
      />
      <q-toggle
        v-if="isInbox"
        v-model="unread"
        :label="'Unread · ' + pending"
      />
    </div>
    <template v-if="supervision && !source">
      <p>
        Schedule a review on another client when a session stops or needs
        attention.
      </p>
      <q-select
        v-if="runningSources.length"
        dense
        outlined
        label="Session to supervise"
        :options="runningSources"
        :model-value="null"
        @update:model-value="(s) => configure(s.name, s.id)"
      />
      <p v-else>No running sessions available.</p>
    </template>
    <p
      v-if="
        page === 'Delegations' &&
        !source &&
        !clients.length &&
        !tasks.length &&
        !error
      "
    >
      No delegation clients or tasks available.
    </p>
    <p v-if="error" class="text-negative">{{ error }}</p>

    <div v-if="source && supervision" class="supervisor">
      <h2>Supervise {{ source.name }} · {{ source.id.slice(-8) }}</h2>
      <p v-if="existing">
        Supervisor on {{ existing.To }} · {{ existing.Status }}
      </p>
      <p v-else-if="!running">
        The source session is no longer online and running.
      </p>
      <p v-else-if="!candidates.length">
        Connect a different paired or MCP-enabled client with a supported
        harness to run a supervisor.
      </p>
      <template v-else>
        <div class="assign">
          <q-select
            outlined
            dense
            v-model="destination"
            label="Supervisor client"
            :options="candidates"
          />
          <q-select
            outlined
            dense
            v-model="harness"
            label="Supervisor harness"
            :options="available"
          />
          <q-input
            outlined
            dense
            v-model="profile"
            label="Supervisor profile"
          />
        </div>
        <q-input
          outlined
          dense
          label="Optional context for the supervisor"
          v-model="notes"
          maxlength="2048"
          autogrow
        />
        <q-toggle
          v-if="
            nodes[source.name]?.CanReportIssues &&
            nodes[source.name].Sessions?.find((s) => s.ID === source.id)
              ?.OneShot
          "
          v-model="onProviderIssue"
          label="Review structured provider errors"
        />
        <p v-if="onProviderIssue">
          Send the issue category for rate, quota, sign-in or context limits and
          repeated errors. A transient error can trigger a review even if the
          run later succeeds.
        </p>
        <q-toggle v-model="failuresOnly" label="Ignore successful exits" />
        <q-toggle
          v-model="onQuiet"
          label="Also review unacknowledged quiet alerts"
        />
        <p v-if="onQuiet">
          Set a quiet interval under Monitor activity on the source session.
          Silence alone cannot establish a stall.
        </p>
        <q-toggle
          v-model="onPermission"
          label="Also review pending tool permission requests"
        />
        <p v-if="onPermission">
          The supervisor cannot answer requests. You still need to review them
          in Approvals.
        </p>
        <q-input
          v-if="nodes[destination]?.CanTimeRuns"
          outlined
          dense
          label="Supervisor runtime limit (minutes)"
          inputmode="numeric"
          v-model="reviewMinutes"
          :error="!validReviewTime"
          error-message="Choose 1 to 10080 or leave blank."
        />
        <p>
          Start one run on {{ destination }} for the first selected alert or
          {{ failuresOnly ? 'an abnormal stop' : 'any stop' }}. It receives the
          source name, session ID, outcome and these notes. No transcript is
          shared. The selected profile can use tools and incur provider charges.
        </p>
        <q-btn
          color="primary"
          no-caps
          label="Schedule supervisor"
          :disable="
            busy ||
            !connected ||
            !validReviewTime ||
            !candidates.includes(destination) ||
            !available.includes(harness) ||
            !profile
          "
          @click="supervise"
        />
      </template>
      <q-btn flat no-caps label="Close setup" @click="source = null" />
    </div>
    <form
      class="assign"
      v-if="page === 'Delegations' && clients.length"
      @submit.prevent="!scheduling && change('propose')"
    >
      <q-select
        outlined
        dense
        label="Destination"
        v-model="to"
        :options="clients"
      />
      <q-input
        outlined
        dense
        label="Task description"
        :error="oversized"
        error-message="Limit the task to 4096 bytes."
        hide-bottom-space
        v-model="description"
        autogrow
        maxlength="4096"
      />
      <q-toggle label="Schedule runs" v-model="scheduling" :disable="busy" />
      <ScheduleRun
        :clients="clients"
        :flows="workflows"
        :description="description"
        v-if="scheduling"
        :key="to"
        :node="nodes[to]"
        :busy="busy"
        :disabled="!connected || !to || !description.trim() || oversized"
        @schedule="scheduleRun"
      />
      <q-btn
        v-else
        type="submit"
        no-caps
        color="primary"
        label="Assign task"
        :disable="busy || !connected || !to || !description.trim() || oversized"
      />
    </form>
    <p v-if="page === 'Delegations' && !scheduling">
      Start approved tasks from the dashboard. Clients with MCP access can also
      claim them from their inbox. Cancelling a task leaves running processes
      active.
    </p>
    <div class="task-list">
      <p
        v-if="
          !visible.length &&
          !error &&
          !(approvals && !decided && requests.length)
        "
        class="empty"
      >
        {{
          approvals
            ? decided
              ? 'No matching decisions.'
              : 'No matching requests.'
            : isInbox
              ? 'No matching messages.'
              : 'No matching tasks.'
        }}
      </p>
      <article
        v-for="item in visible"
        :key="item.key"
        :class="{ unread: isInbox && !read.has(item.key) }"
      >
        <div class="row items-center justify-between" v-if="isInbox">
          <small>{{ item.kind.toUpperCase() }}</small>
          <q-btn
            flat
            dense
            no-caps
            :label="read.has(item.key) ? 'Mark unread' : 'Mark read'"
            @click="mark([item.key], !read.has(item.key))"
          />
        </div>
        <template v-if="item.session">
          <b
            >{{ item.client }} · {{ item.session.Tool }} /
            {{ item.session.Profile }}</b
          >
          <p>No output since {{ new Date(item.updated).toLocaleString() }}.</p>
          <q-btn
            flat
            no-caps
            label="View session"
            @click="
              emit(
                'inspect',
                { To: item.client, SessionID: item.session.ID },
                false,
              )
            "
          />
          <q-btn
            color="primary"
            no-caps
            label="Acknowledge"
            :disable="busy || !connected"
            @click="acknowledge(item)"
          />
        </template>
        <template v-for="task in item.task ? [item.task] : []" :key="task.ID">
          <p v-if="task.Workflow">
            <small v-if="task.Workflow.Hook"
              >Webhook event · {{ task.Workflow.Event }} ·
            </small>
            <small
              >{{ task.Workflow.Name }} · Stage {{ task.Workflow.Number
              }}<template v-if="task.Workflow.Index">
                · Task {{ task.Workflow.Index }}</template
              ><template v-if="task.Workflow.Needs?.length">
                · After tasks {{ task.Workflow.Needs.join(', ') }}</template
              ></small
            >
          </p>
          <b v-if="task.Supervisor"
            >Supervisor · {{ task.Supervisor.Source }} /
            {{ task.Supervisor.Session.slice(-8) }} → {{ task.To }} ·
            {{ task.Supervisor.Tool }} / {{ task.Supervisor.Profile }}</b
          >
          <b v-else
            >{{ task.From || 'Operator' }} → {{ task.To || 'Operator' }}</b
          >
          · {{ task.Status }} · {{ new Date(task.Updated).toLocaleString() }}
          <p v-if="task.Supervisor && task.Status === 'watching'">
            {{ task.Supervisor.FailuresOnly ? 'Abnormal stops' : 'Any stop' }}
            <span v-if="task.Supervisor.OnProviderIssue">
              · Provider diagnostics</span
            >
            <span v-if="task.Supervisor.OnQuiet"> · Quiet alerts</span>
            <span v-if="task.Supervisor.OnPermission"> · Tool requests</span>
            <span v-if="task.Supervisor.TimeoutMinutes">
              · {{ task.Supervisor.TimeoutMinutes }} min limit</span
            >
          </p>
          <p v-if="task.StageRetry">
            {{
              task.Status === 'waiting'
                ? 'Rate-limit retry after ' +
                  new Date(task.RetryAfter).toLocaleString()
                : 'One rate-limit retry authorized'
            }}
          </p>
          <p v-if="task.Schedule">
            <span v-if="task.Schedule.Candidates?.length">
              · Eligible machines
              {{ task.Schedule.Candidates.join(', ') }}</span
            >
            <span v-if="task.Schedule.ReportWorkflow"
              >Workflow digest ·
              {{
                workflows.find((f) => f.ID === task.Schedule.ReportWorkflow)
                  ?.Name || 'Workflow unavailable'
              }}
              ·
            </span>
            <span v-if="task.SeriesID"
              >Run {{ task.Occurrence }} of {{ task.TotalRuns }} · </span
            >Scheduled · {{ new Date(task.Schedule.At).toLocaleString() }} ·
            {{ task.Schedule.Tool }} / {{ task.Schedule.Profile }}
            <span v-if="task.Schedule.RetryRateLimit">
              ·
              {{
                task.Previous?.length
                  ? 'Retry used or pending'
                  : 'One rate-limit retry allowed'
              }}</span
            >
            <span v-if="task.RetryAfter && task.Status === 'waiting'">
              · Retry after
              {{ new Date(task.RetryAfter).toLocaleString() }}</span
            >
            <span v-if="task.Schedule.MaxCPU">
              · CPU ≤ {{ task.Schedule.MaxCPU }}%</span
            >
            <span v-if="task.Schedule.MinAvailableMiB">
              · Available RAM ≥ {{ task.Schedule.MinAvailableMiB }} MiB</span
            >
            <span v-if="task.Schedule.Priority">
              · {{ task.Schedule.Priority > 0 ? 'High' : 'Low' }} priority</span
            >
            <span v-if="task.Schedule.MaxDelayMinutes">
              · Dispatch by
              {{
                new Date(
                  Date.parse(task.Schedule.At) +
                    task.Schedule.MaxDelayMinutes * 60000,
                ).toLocaleString()
              }}</span
            >
            <span v-if="task.Schedule.TimeoutMinutes">
              · {{ task.Schedule.TimeoutMinutes }} min limit</span
            >
          </p>
          <p v-if="task.Assignment">
            Launch defaults · {{ task.Assignment.Role }} ·
            {{ task.Assignment.Tool }} / {{ task.Assignment.Profile }}
            {{ task.Assignment.WorkDir }}
          </p>
          <p v-if="task.BaseCommit">
            Starting commit · <code>{{ task.BaseCommit }}</code>
          </p>
          <p v-if="task.RunDir">Checkout · {{ task.RunDir }}</p>
          <p v-if="task.Handoff">
            Published commit · {{ task.Handoff.Branch || 'Detached HEAD' }} ·
            <code>{{ task.Handoff.Head }}</code>
          </p>
          <PullRequest
            v-if="task.Handoff && task.Workflow?.ProjectID"
            :key="task.ID"
            :task="task"
            :repository="
              projects.find((p) => p.ID === task.Workflow.ProjectID)?.Repository
            "
          />
          <p v-if="task.Workflow?.Paused">
            <b>Paused</b> · Resume this workflow in Factory before starting
            work.
          </p>
          <p>{{ task.Description }}</p>
          <p v-if="task.Workflow?.RequireCommit">
            Requires a published commit from at least one dependency.
          </p>
          <div
            v-if="task.Messages?.length || task.Status === 'claimed'"
            class="q-my-md"
          >
            <small
              >TASK DISCUSSION · {{ task.Messages?.length || 0 }} / 32</small
            >
            <div
              v-for="(note, index) in task.Messages"
              :key="index"
              class="q-my-sm"
            >
              <b>{{ note.From ? 'Client · ' + note.From : 'Operator' }}</b> ·
              {{ new Date(note.At).toLocaleString() }}
              <p style="white-space: pre-wrap; overflow-wrap: anywhere">
                {{ note.Text }}
              </p>
            </div>
            <template
              v-if="task.Status === 'claimed' && !(task.Messages?.length >= 32)"
            >
              <q-input
                outlined
                dense
                autogrow
                label="Message participants"
                hint="Visible to both clients and operators. Up to 2048 bytes."
                v-model="taskNotes[task.ID]"
                maxlength="2048"
                :disable="busy || !connected"
              />
              <q-btn
                no-caps
                flat
                color="primary"
                label="Post message"
                :disable="busy || !connected || !validNote(task.ID)"
                @click="postNote(task.ID)"
              />
            </template>
          </div>
          <q-btn
            v-if="task.Supervisor && task.Status === 'completed'"
            flat
            no-caps
            label="Draft follow-up"
            @click="followUp(task)"
          />
          <p v-if="task.Result"><b>Result</b> {{ task.Result }}</p>
          <div v-if="approvals && decided">
            <p v-for="entry in task.Decisions" :key="entry.At">
              <b>Operator decision</b> · {{ entry.Action }} ·
              {{ new Date(entry.At).toLocaleString() }}
            </p>
          </div>
          <template v-else>
            <template v-if="task.Status === 'question'">
              <q-select
                v-if="task.Choices?.length"
                dense
                outlined
                :label="'Answer for ' + task.From"
                :options="task.Choices"
                v-model="results[task.ID]"
              />
              <q-input
                v-else
                outlined
                dense
                autogrow
                maxlength="8192"
                :label="'Reply to ' + task.From"
                v-model="results[task.ID]"
              />
              <q-btn
                no-caps
                color="primary"
                label="Send reply"
                :disable="busy || !connected || !results[task.ID]?.trim()"
                @click="change('answer', task.ID)"
              />
              <q-btn
                no-caps
                flat
                label="Decline"
                :disable="busy || !connected"
                @click="change('reject', task.ID)"
              />
            </template>
            <template v-if="task.Status === 'pending'">
              <template v-if="task.Workflow">
                <p>
                  Check the instructions before sharing with {{ task.To }}.
                  Rejecting this step also rejects blocked downstream work.
                </p>
                <details v-for="previous in preceding(task)" :key="previous.ID">
                  <summary>
                    Review prior result · {{ previous.To }} /
                    {{ previous.ID.slice(-6) }}
                  </summary>
                  <p>{{ previous.Result }}</p>
                  <q-btn
                    flat
                    no-caps
                    v-if="role === 'owner'"
                    label="Add to draft"
                    @click="includeResult(task, previous)"
                  />
                </details>
                <q-input
                  outlined
                  dense
                  autogrow
                  :error="tooLong(task)"
                  error-message="Use at most 4096 bytes."
                  maxlength="4096"
                  :readonly="role !== 'owner'"
                  label="Instructions to approve"
                  :model-value="instructions[task.ID] ?? task.Description"
                  @update:model-value="
                    (value) => (instructions[task.ID] = value)
                  "
                />
              </template>
              <q-btn
                color="primary"
                no-caps
                :disable="
                  busy ||
                  !connected ||
                  task.Workflow?.Paused ||
                  role === 'viewer' ||
                  tooLong(task) ||
                  !(instructions[task.ID] ?? task.Description).trim()
                "
                label="Approve"
                @click="change('approve', task.ID)"
              />
              <q-btn
                flat
                no-caps
                :disable="busy || !connected || role === 'viewer'"
                label="Reject"
                @click="change('reject', task.ID)"
              />
            </template>
            <q-btn
              v-if="task.Status === 'ready' && role === 'owner'"
              no-caps
              color="primary"
              label="Configure run"
              :disable="
                busy ||
                !connected ||
                task.Workflow?.Paused ||
                !nodes[task.To]?.Online ||
                !nodes[task.To]?.TaskTools?.length
              "
              @click="emit('inspect', task, true)"
            />
            <q-btn
              v-if="
                task.SessionID &&
                nodes[task.To]?.Sessions?.some((s) => s.ID === task.SessionID)
              "
              no-caps
              flat
              label="View session"
              @click="emit('inspect', task, false)"
            />
            <template v-if="task.Status === 'review'">
              <q-input
                outlined
                dense
                autogrow
                :label="
                  task.Supervisor || task.Schedule
                    ? 'Private review summary'
                    : 'Summary to share with requester'
                "
                v-model="results[task.SessionID]"
                maxlength="8192"
              />
              <WorkspaceGit
                v-if="
                  task.Workflow &&
                  task.RunDir &&
                  nodes[task.To]?.CanHandoff &&
                  nodes[task.To]?.Sessions?.some(
                    (s) => s.ID === task.SessionID && s.Status === 'exited',
                  )
                "
                :key="task.SessionID"
                :node="nodes[task.To]"
                :path="task.RunDir"
                :api="api"
                :online="connected && nodes[task.To].Online"
                :review="task"
                :summary="results[task.SessionID]"
                :busy="busy"
                inspect-only
                @publish="publishStage(task, $event)"
              />
              <q-btn
                color="primary"
                no-caps
                :label="
                  task.Supervisor || task.Schedule
                    ? 'Save review'
                    : 'Publish result'
                "
                :disable="
                  busy || !connected || !results[task.SessionID]?.trim()
                "
                @click="change('publish', task.ID, task.SessionID)"
              />
            </template>
            <q-btn
              v-if="
                !task.Supervisor &&
                !task.Schedule &&
                ['failed', 'interrupted', 'review'].includes(task.Status)
              "
              flat
              no-caps
              label="Return to inbox"
              :disable="busy || !connected || task.Workflow?.Paused"
              @click="change('reopen', task.ID, task.SessionID)"
            />
            <q-btn
              v-if="
                [
                  'watching',
                  'waiting',
                  'ready',
                  'claimed',
                  'review',
                  'failed',
                  'interrupted',
                ].includes(task.Status)
              "
              flat
              no-caps
              :disable="busy || !connected"
              :label="
                task.Supervisor
                  ? 'Cancel supervision'
                  : task.Schedule
                    ? 'Cancel scheduled run'
                    : 'Cancel task'
              "
              @click="change('cancel', task.ID)"
            />
            <q-btn
              v-if="task.SeriesID && task.Status === 'waiting'"
              flat
              no-caps
              :disable="busy || !connected"
              label="Cancel remaining runs"
              @click="change('cancel-series', task.ID)"
            />
          </template>
        </template>
      </article>
    </div>
  </section>
</template>
<style scoped>
.supervisor {
  padding: 14px;
  background: var(--hd-c-bg);
  border-radius: 12px;
}
.supervisor h2 {
  font-size: 18px;
  line-height: 1.4;
  margin: 0 0 12px;
}
.delegations {
  grid-column: 1/-1;
  min-width: 0;
}
.assign {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin: 16px 0;
  padding: 0;
  border: 0;
  width: auto;
}
.assign .q-field {
  flex: 1 1 170px;
}
.task-list {
  display: grid;
  gap: 14px;
  grid-template-columns: minmax(0, 1fr);
  margin-top: 20px;
}
article {
  padding: 18px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 14px;
  overflow-wrap: anywhere;
}
article.unread {
  border-left: 4px solid var(--hd-c-link);
}
article .q-btn {
  margin: 4px 6px 4px 0;
}
.empty {
  padding: 24px;
  text-align: center;
  background: var(--hd-c-bg);
  border-radius: 12px;
}
article p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 8px 0;
}
</style>
