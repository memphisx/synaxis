<script setup>
import ReviewHistory from './ReviewHistory.vue'
import { apiFetch } from './access.js'
import EmptyState from './EmptyState.vue'
import RunVitals from './RunVitals.vue'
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
import { Notify, exportFile } from 'quasar'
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
const emit = defineEmits([
  'profile-issue',
  'inspect',
  'navigate',
  'launch-role',
  'open-session',
])
const projects = ref([])
const budgetChannel = ref(false)
async function saveNote(body) {
  await request(body)
  await refresh()
}
async function saveProject(Project) {
  const saved = await request({ Action: 'project', Project })
  await refresh()
  return saved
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
    const created = await request({
      Action: Runs > 1 ? 'schedule-series' : 'schedule',
      Runs,
      IntervalMinutes,
      Schedule,
      To: to.value,
      Description: description.value,
    })
    openCreated(created)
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
      (i.session || i.profile)?.Tool,
      (i.session || i.profile)?.Profile,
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
        .filter(
          (s) =>
            s.Status === 'running' &&
            !tasks.value.some(
              (t) =>
                t.Supervisor &&
                ((t.To === n.Name && t.SessionID === s.ID) ||
                  (t.Status !== 'cancelled' &&
                    t.Supervisor.Source === n.Name &&
                    t.Supervisor.Session === s.ID)),
            ),
        )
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
  backup = ref(''),
  backupAfter = ref(5),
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
const reviewProfiles = computed(
  () =>
    props.nodes[destination.value]?.Machine?.Profiles?.[harness.value] || [],
)
const backups = computed(() =>
  reviewProfiles.value.includes(profile.value)
    ? candidates.value.filter((name) => {
        const n = props.nodes[name]
        return (
          name !== destination.value &&
          n.TaskTools.includes(harness.value) &&
          n.Machine?.Profiles?.[harness.value]?.includes(profile.value) &&
          (!reviewMinutes.value || n.CanTimeRuns)
        )
      })
    : [],
)
watch([destination, harness], () => {
  profile.value = reviewProfiles.value[0] || 'default'
})
watch([destination, harness, profile], () => {
  backup.value = ''
})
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
  settingUp.value = false
  source.value = { name, id }

  await refresh()
  destination.value = candidates.value[0] || ''
  harness.value = available.value[0] || ''
  notes.value = ''
  profile.value = reviewProfiles.value[0] || 'default'
  backup.value = ''
  backupAfter.value = 5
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
async function openMessage(key) {
  emit('navigate', 'Inbox')
  if (!key) return
  unread.value = false
  await nextTick()
  if (listed.value.some((row) => row.key === key)) choose(key)
  else Notify.create('This message is no longer available.')
}
function reviewFromChat(text) {
  if (description.value.trim())
    return Notify.create(
      'Finish the existing delegation draft before creating a review.',
    )
  if (!clients.value.length) return Notify.create('No destination available.')
  scheduling.value = false
  description.value = text
  to.value = ''
  emit('navigate', 'Delegations')
  newTask()
}
defineExpose({
  reviewFromChat,
  openMessage,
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
    const response = await apiFetch('/api', {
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
          Backup: backup.value || undefined,
          BackupAfter: backup.value ? backupAfter.value : undefined,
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
  composing.value = true
  to.value = clients.value.includes(task.Supervisor.Source)
    ? task.Supervisor.Source
    : task.To
  description.value = task.Result
  if (new TextEncoder().encode(task.Result).length > 4096)
    Notify.create('Shorten the review to 4096 bytes before assigning it.')
  panel.value?.scrollIntoView()
}
async function request(body, signal) {
  const response = await apiFetch('/tasks', {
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
    budgetChannel.value = !!data.BudgetChannel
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
    const created = await request(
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
    if (Action === 'propose') openCreated(created)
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

const settingUp = ref(false)
function beginSetup() {
  if (runningSources.value.length) settingUp.value = true
  else
    emit('navigate', Object.keys(props.nodes).length ? 'New session' : 'Pair')
}
watch(
  () => props.page,
  () => (settingUp.value = false),
)
const queue = computed(() => props.page === 'Delegations')
const reader = computed(() => queue.value || isInbox.value || approvals.value)
const responseID = ref('')
const drafting = computed(() => queue.value && composing.value)
watch([() => props.page, decided], () => {
  detail.value = false
  responseID.value = ''
  filter.value = 'All'
  search.value = ''
})
function subject(i) {
  if (i.update) return i.client + ' · Update ' + i.update.Result
  return (
    i.task?.Description ||
    [
      i.client,
      (i.session || i.profile)?.Tool,
      (i.session || i.profile)?.Profile,
    ].join(' · ')
  )
}
function saveArtifact(note) {
  if (
    exportFile(
      note.Artifact + '.txt',
      note.Text,
      'text/plain;charset=utf-8',
    ) !== true
  )
    Notify.create('Could not save the artifact.')
}
function kindName(i) {
  return isInbox.value ? i.kind : labels[i.kind] || i.kind
}
const composing = ref(false),
  selected = ref(''),
  detail = ref(false),
  group = ref('All')
const labels = {
  question: 'Reply needed',
  pending: 'Approval needed',
  review: 'Review result',
  ready: 'Ready to run',
  claimed: 'Claimed',
  dispatched: 'Running',
  waiting: 'Scheduled',
  failed: 'Failed',
  interrupted: 'Interrupted',
  completed: 'Completed',
  cancelled: 'Cancelled',
  rejected: 'Rejected',
}
const groups = ['All', 'Needs you', 'Active', 'Closed']
function bucket(i) {
  if (
    ['question', 'pending', 'review', 'failed', 'interrupted'].includes(i.kind)
  )
    return 'Needs you'
  if (
    ['completed', 'cancelled', 'rejected', 'answered', 'declined'].includes(
      i.kind,
    )
  )
    return 'Closed'
  return 'Active'
}
const matches = (i, g) => g === 'All' || bucket(i) === g
const listed = computed(() =>
  !queue.value
    ? visible.value
    : visible.value
        .filter((i) => matches(i, group.value))
        .sort((a, b) => groups.indexOf(bucket(a)) - groups.indexOf(bucket(b))),
)
const current = computed(
  () =>
    listed.value.find(
      (i) => i.key === (queue.value ? selected.value : responseID.value),
    ) || listed.value[0],
)
const displayed = computed(() =>
  !reader.value
    ? visible.value
    : drafting.value || !current.value
      ? []
      : [current.value],
)
const live = computed(() => {
  const t = current.value?.task
  return (
    t?.SessionID &&
    props.nodes[t.To]?.Sessions?.find((s) => s.ID === t.SessionID)
  )
})
watch(current, (i) => {
  if (queue.value && i && !selected.value && !composing.value)
    selected.value = i.key
})
watch(current, (i) => {
  if (!reader.value || queue.value) return
  if (detail.value && i?.key !== responseID.value) detail.value = false
  responseID.value = i?.key || ''
})
function choose(id) {
  if (!queue.value) {
    responseID.value = id
    detail.value = true
    return
  }
  selected.value = id
  composing.value = false
  detail.value = true
}
function openCreated(result) {
  description.value = ''
  scheduling.value = false
  search.value = ''
  group.value = 'All'
  choose(result?.ID || '')
}
function closeDetail() {
  composing.value = false
  detail.value = false
}
function newTask() {
  if (!clients.value.length) return emit('navigate', 'Pair')
  if (!clients.value.includes(to.value))
    to.value = clients.value.length === 1 ? clients.value[0] : ''
  composing.value = true
}
const firstTask = computed(
  () => queue.value && !items.value.length && !composing.value,
)
const hasDecisions = computed(() =>
  tasks.value.some((t) => t.Decisions?.length),
)
</script>
<template>
  <Projects
    ref="projectList"
    :spend="spend"
    :history-error="historyError"
    v-if="page === 'Projects' && (boardReady || projects.length)"
    :projects="projects"
    :budget-channel="budgetChannel"
    :save="saveProject"
    :api="api"
    :owner="role === 'owner'"
    :owner-token="role === 'owner' ? operatorKey : undefined"
    :save-note="saveNote"
    :nodes="nodes"
    :connected="connected"
    :workflows="workflows"
    @plan="(p) => showWorkflow('', p)"
    @inspect="showWorkflow"
    @open-session="(client, id) => emit('open-session', client, id)"
    @launch="(role, p) => emit('launch-role', role, p)"
  />
  <section
    v-else
    ref="panel"
    class="delegations"
    :class="{ 'queue-page': reader }"
  >
    <div class="row items-center justify-between">
      <h1>{{ page }}</h1>
      <q-btn
        v-if="queue && items.length && !composing && role === 'owner'"
        no-caps
        color="primary"
        :label="clients.length ? 'New task' : 'Pair a client'"
        :disable="busy || !connected"
        @click="newTask"
      />
      <q-btn
        v-if="isInbox && items.length"
        flat
        no-caps
        :label="'Mark visible read'"
        :disable="!visible.some((i) => !read.has(i.key))"
        @click="mark(visible.map((i) => i.key))"
      />
    </div>
    <EmptyState
      v-if="boardReady && !error && isInbox && !items.length"
      title="Your inbox is empty"
      message="Questions, session alerts and review requests will appear here."
    />
    <EmptyState
      v-if="
        boardReady &&
        !error &&
        approvals &&
        !items.length &&
        !requests.length &&
        !hasDecisions
      "
      title="No approvals waiting"
      message="When an agent needs permission or a decision, you can respond here."
    />
    <template v-else-if="approvals">
      <p v-if="!decided && !items.length && !requests.length && hasDecisions">
        No approvals waiting
      </p>
      <q-toggle
        v-if="hasDecisions"
        v-model="decided"
        label="Decision history"
      />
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
      v-if="page === 'Factory' && (boardReady || workflows.length)"
      @clients="emit('navigate', 'Pair')"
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
    <div class="assign" v-if="!reader && items.length">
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
    <EmptyState
      v-if="
        supervision &&
        boardReady &&
        !source &&
        !items.length &&
        !settingUp &&
        !error
      "
      title="No supervisors yet"
      :message="
        runningSources.length
          ? 'Choose a running session for another agent to watch.'
          : 'Start a session before assigning a supervisor.'
      "
      :action="
        runningSources.length
          ? 'Set up supervision'
          : Object.keys(nodes).length
            ? 'New session'
            : role === 'owner'
              ? 'Pair a client'
              : ''
      "
      @create="beginSetup"
    />
    <template v-if="supervision && !source && (items.length || settingUp)">
      <p>
        Schedule a review on another client when a session stops or needs
        attention.
      </p>
      <div
        v-if="runningSources.length"
        class="destinations"
        role="group"
        aria-label="Session to supervise"
      >
        <button
          v-for="s in runningSources"
          :key="JSON.stringify([s.name, s.id])"
          @click="configure(s.name, s.id)"
        >
          {{ s.label }}
        </button>
      </div>
      <p v-else>No running sessions available.</p>
    </template>
    <EmptyState
      v-if="firstTask && boardReady && !error"
      title="No delegated tasks yet"
      :message="
        role !== 'owner'
          ? 'Tasks assigned to your clients will appear here.'
          : clients.length
            ? 'Assign work to a client and follow its progress here.'
            : 'Connect a client to give it your first task.'
      "
      :action="
        role === 'owner' ? (clients.length ? 'New task' : 'Pair a client') : ''
      "
      :disabled="busy || !connected"
      @create="newTask"
    />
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
        <div class="review-target">
          <div class="destinations" role="group" aria-label="Supervisor client">
            <small>Client</small>
            <button
              v-for="c in candidates"
              :key="c"
              :aria-pressed="destination === c"
              @click="destination = c"
            >
              {{ c }}
            </button>
          </div>
          <div
            class="destinations"
            role="group"
            aria-label="Supervisor harness"
          >
            <small>Harness</small>
            <button
              v-for="tool in available"
              :key="tool"
              :aria-pressed="harness === tool"
              @click="harness = tool"
            >
              {{ tool }}
            </button>
          </div>
          <div
            v-if="reviewProfiles.length"
            class="destinations"
            role="group"
            aria-label="Supervisor profile"
          >
            <small>Profile</small>
            <button
              v-for="p in reviewProfiles"
              :key="p"
              :aria-pressed="profile === p"
              @click="profile = p"
            >
              {{ p }}
            </button>
          </div>
          <q-input
            v-else
            dense
            outlined
            v-model="profile"
            label="Supervisor profile"
          />
          <details v-if="backups.length || backup">
            <summary>Backup client · {{ backup || 'Off' }}</summary>
            <div class="destinations" role="group" aria-label="Backup client">
              <button :aria-pressed="!backup" @click="backup = ''">Off</button>
              <button
                v-for="c in backups"
                :key="c"
                :aria-pressed="backup === c"
                @click="backup = c"
              >
                {{ c }}
              </button>
            </div>
            <div
              v-if="backup"
              class="destinations"
              role="group"
              aria-label="Backup delay"
            >
              <small>After</small>
              <button
                v-for="m in [1, 5, 15, 30, 60]"
                :key="m"
                :aria-pressed="backupAfter === m"
                @click="backupAfter = m"
              >
                {{ m }} min
              </button>
            </div>
          </details>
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
        <q-toggle v-model="onQuiet" label="Review quiet alerts" />
        <p v-if="onQuiet">
          Set a quiet interval under Monitor activity on the source session.
          Silence alone cannot establish a stall.
        </p>
        <q-toggle v-model="onPermission" label="Review pending tool requests" />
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
          The first matching event sends one review request with the client
          name, session ID, outcome and notes. Tool use and provider charges may
          apply.
        </p>
        <p v-if="backup && !backups.includes(backup)" role="alert">
          Backup unavailable. Select a compatible client or turn off backup.
        </p>
        <p v-else-if="backup">
          If the review is still queued after {{ backupAfter }} min,
          {{ backup }} can take it with its own {{ profile }} profile.
        </p>
        <q-btn
          color="primary"
          no-caps
          label="Schedule supervisor"
          :disable="
            busy ||
            !connected ||
            !validReviewTime ||
            (!!backup && !backups.includes(backup)) ||
            (reviewProfiles.length > 0 && !reviewProfiles.includes(profile)) ||
            !candidates.includes(destination) ||
            !available.includes(harness) ||
            !profile
          "
          @click="supervise"
        />
      </template>
      <q-btn flat no-caps label="Close setup" @click="source = null" />
    </div>
    <div
      v-if="!firstTask"
      :class="
        reader
          ? [
              'delegation-grid',
              { 'detail-open': detail || drafting, solo: !items.length },
            ]
          : 'pass'
      "
    >
      <div v-if="reader && items.length" class="task-queue">
        <q-input
          dense
          outlined
          type="search"
          v-model="search"
          :label="
            queue
              ? 'Search tasks'
              : isInbox
                ? 'Search inbox'
                : 'Search approvals'
          "
        />
        <div v-if="queue" class="buckets">
          <button
            v-for="g in groups"
            :key="g"
            type="button"
            :aria-pressed="group === g"
            @click="group = g"
          >
            {{ g }}
            <span>{{ visible.filter((i) => matches(i, g)).length }}</span>
          </button>
        </div>
        <div v-else class="buckets">
          <button
            v-for="f in filters"
            :key="f"
            :aria-pressed="filter === f"
            @click="filter = f"
          >
            {{ labels[f] || f }}
          </button>
          <button
            v-if="isInbox"
            :aria-pressed="unread"
            @click="unread = !unread"
          >
            Unread · {{ pending }}
          </button>
        </div>
        <p v-if="!listed.length">
          {{
            queue
              ? 'No tasks match these filters.'
              : isInbox
                ? 'No matching messages.'
                : 'No matching requests.'
          }}
        </p>
        <button
          class="task-row"
          v-for="i in listed"
          :key="i.key"
          :class="{ unread: isInbox && !read.has(i.key) }"
          :aria-pressed="!drafting && current?.key === i.key"
          @click="choose(i.key)"
        >
          <b>{{ subject(i) }}</b>
          <span :class="{ attention: bucket(i) === 'Needs you' }">{{
            kindName(i)
          }}</span>
          <small v-if="i.task"
            >{{ i.task.From || 'Operator' }} → {{ i.task.To || 'Operator' }}
            <template v-if="i.task.TotalRuns"
              >· Run {{ i.task.Occurrence }} of {{ i.task.TotalRuns }}</template
            ></small
          >
          <small v-else>No recent output</small>
          <small>{{
            new Date(i.updated).toLocaleString(undefined, {
              month: 'short',
              day: 'numeric',
              hour: '2-digit',
              minute: '2-digit',
            })
          }}</small>
        </button>
      </div>
      <div :class="reader ? 'task-detail' : 'pass'">
        <q-btn
          v-if="reader && !drafting && items.length"
          class="back-list"
          dense
          flat
          no-caps
          :label="
            queue
              ? 'Back to tasks'
              : isInbox
                ? 'Back to inbox'
                : 'Back to approvals'
          "
          @click="closeDetail"
        />
        <form
          class="compose"
          v-if="queue && composing"
          @submit.prevent="
            !busy &&
            connected &&
            clients.includes(to) &&
            description.trim() &&
            !oversized &&
            !scheduling &&
            change('propose')
          "
        >
          <div class="row items-center justify-between">
            <b>New task</b
            ><q-btn dense flat no-caps label="Close" @click="closeDetail" />
          </div>
          <strong>Assign to</strong>
          <div class="destinations">
            <button
              type="button"
              v-for="name in clients"
              :key="name"
              :aria-label="
                [
                  'Assign to',
                  name,
                  nodes[name]
                    ? nodes[name].Online
                      ? 'Online'
                      : 'Offline'
                    : '',
                ]
                  .join(' ')
                  .trim()
              "
              :aria-pressed="name === to"
              @click="to = name"
            >
              {{ name }}
              <small aria-hidden="true" v-if="nodes[name]">{{
                nodes[name].Online ? 'Online' : 'Offline'
              }}</small>
            </button>
          </div>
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
          <q-toggle
            label="Schedule runs"
            v-model="scheduling"
            :disable="busy"
          />
          <ScheduleRun
            :clients="clients"
            :flows="workflows"
            :description="description"
            v-if="scheduling"
            :key="to"
            :node="nodes[to]"
            :busy="busy"
            :disabled="
              !connected ||
              !clients.includes(to) ||
              !description.trim() ||
              oversized
            "
            @schedule="scheduleRun"
          />
          <q-btn
            v-else
            type="submit"
            no-caps
            color="primary"
            label="Assign task"
            :disable="
              busy ||
              !connected ||
              !clients.includes(to) ||
              !description.trim() ||
              oversized
            "
          />
        </form>
        <div class="task-list" v-if="!drafting">
          <p
            v-if="!reader && items.length && !visible.length && !error"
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
            v-for="item in displayed"
            :key="item.key"
            :class="{ unread: isInbox && !read.has(item.key) }"
          >
            <div class="row items-center justify-between" v-if="isInbox">
              <strong>{{ item.kind }}</strong>
              <q-btn
                flat
                dense
                no-caps
                :label="read.has(item.key) ? 'Mark unread' : 'Mark read'"
                @click="mark([item.key], !read.has(item.key))"
              />
            </div>
            <template v-if="item.update">
              <b>{{ subject(item) }}</b>
              <p>
                Check the client service and its connection before retrying.
              </p>
              <q-btn
                no-caps
                flat
                color="primary"
                label="View clients"
                @click="emit('navigate', 'Clients')"
              />
            </template>
            <template v-else-if="item.profile">
              <b>{{ subject(item) }}</b>
              <p>{{ item.issue }}</p>
              <q-btn
                v-if="role === 'owner'"
                no-caps
                color="primary"
                label="Check profile"
                @click="
                  emit(
                    'profile-issue',
                    item.client,
                    item.profile.Tool,
                    item.profile.Profile,
                  )
                "
              />
            </template>
            <template v-else-if="item.session">
              <b
                >{{ item.client }} · {{ item.session.Tool }} /
                {{ item.session.Profile }}</b
              >
              <p v-if="item.issue">{{ item.issue }}</p>
              <p v-else>
                <strong v-if="item.possibleInput"
                  >Check Terminal for a confirmation prompt.</strong
                >
                No output since {{ new Date(item.updated).toLocaleString() }}.
              </p>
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
                v-if="
                  item.issue &&
                  item.session.ProviderIssue === 'auth' &&
                  role === 'owner'
                "
                no-caps
                label="Check profile"
                color="primary"
                @click="
                  emit(
                    'profile-issue',
                    item.client,
                    item.session.Tool,
                    item.session.Profile,
                  )
                "
              />
              <q-btn
                v-if="!item.issue"
                color="primary"
                no-caps
                label="Acknowledge"
                :disable="busy || !connected"
                @click="acknowledge(item)"
              />
            </template>
            <template
              v-for="task in item.task ? [item.task] : []"
              :key="task.ID"
            >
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
              <details v-if="task.SourceTask">
                <summary>
                  {{
                    task.RequestKind === 'review' ? 'Peer review' : 'Assistance'
                  }}
                  · View original task
                </summary>
                <p>
                  {{
                    tasks.find((t) => t.ID === task.SourceTask)?.Description ||
                    'Original task no longer retained.'
                  }}
                </p>
                <small
                  >Only the request below goes to {{ task.To }} after
                  approval.</small
                >
              </details>
              <template v-if="reader">
                <div class="task-meta">
                  <strong v-if="!isInbox">{{ kindName(item) }}</strong><small>{{
                    new Date(task.Updated).toLocaleString()
                  }}</small>
                </div>
                <h2>{{ task.Description }}</h2>
                <div class="route-line">
                  {{ task.From || 'Operator' }} → {{ task.To || 'Operator' }}
                </div>
                <RunVitals
                  v-if="live"
                  :cpu="live.CPU"
                  :memory="live.RSS / 1024"
                  :last="live.Status !== 'running'"
                />
                <p v-if="item.kind === 'ready'">
                  Configure a run now or let {{ task.To }} claim this task.
                </p>
              </template>
              <template v-else>
                <b v-if="task.Supervisor"
                  >Supervisor · {{ task.Supervisor.Source }} /
                  {{ task.Supervisor.Session.slice(-8) }} → {{ task.To }} ·
                  {{ task.Supervisor.Tool }} / {{ task.Supervisor.Profile }}</b
                >
                <b v-else
                  >{{ task.From || 'Operator' }} →
                  {{ task.To || 'Operator' }}</b
                >
                · {{ task.Status }} ·
                {{ new Date(task.Updated).toLocaleString() }}
              </template>
              <p v-if="task.Supervisor && task.Previous?.length">
                Review retried on {{ task.To }} ·
                {{ new Date(task.Previous[0].Reopened).toLocaleString() }} ·
                Previous run {{ task.Previous[0].SessionID.slice(-8) }}
              </p>
              <p v-else-if="task.Supervisor?.Backup">
                {{
                  task.To === task.Supervisor.Backup
                    ? 'Backup selected'
                    : 'Backup after ' + task.Supervisor.BackupAfter + ' min'
                }}
                · {{ task.Supervisor.Destination }} →
                {{ task.Supervisor.Backup }}
              </p>
              <p v-if="task.Supervisor && task.Status === 'watching'">
                {{
                  task.Supervisor.FailuresOnly ? 'Abnormal stops' : 'Any stop'
                }}
                <span v-if="task.Supervisor.OnProviderIssue">
                  · Provider diagnostics</span
                >
                <span v-if="task.Supervisor.OnQuiet"> · Quiet alerts</span>
                <span v-if="task.Supervisor.OnPermission">
                  · Tool requests</span
                >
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
                  · Available RAM ≥
                  {{ task.Schedule.MinAvailableMiB }} MiB</span
                >
                <span v-if="task.Schedule.Priority">
                  ·
                  {{ task.Schedule.Priority > 0 ? 'High' : 'Low' }}
                  priority</span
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
                Published commit ·
                {{ task.Handoff.Branch || 'Detached HEAD' }} ·
                <code>{{ task.Handoff.Head }}</code>
              </p>
              <PullRequest
                v-if="task.Handoff && task.Workflow?.ProjectID"
                :key="task.ID"
                :task="task"
                :repository="
                  projects.find((p) => p.ID === task.Workflow.ProjectID)
                    ?.Repository
                "
              />
              <p v-if="task.Workflow?.Paused">
                <b>Paused</b> · Resume this workflow in Factory before starting
                work.
              </p>
              <template v-if="supervision && task.Supervisor">
                <ReviewHistory
                  :task="task"
                  :source="nodes[task.Supervisor.Source]"
                  @open="
                    emit(
                      'open-session',
                      task.Supervisor.Source,
                      task.Supervisor.Session,
                    )
                  "
                  @navigate="emit('navigate', $event)"
                  @profile="
                    emit(
                      'profile-issue',
                      task.Supervisor.Source,
                      $event.Tool,
                      $event.Profile,
                    )
                  "
                />
                <details v-if="task.Trigger">
                  <summary>Review prompt · {{ task.Trigger }}</summary>
                  <p>{{ task.Description }}</p>
                </details>
                <p v-else-if="task.Description">{{ task.Description }}</p>
              </template>
              <p v-else-if="!reader">{{ task.Description }}</p>
              <p v-if="task.Workflow?.RequireCommit">
                Requires a published commit from at least one dependency.
              </p>
              <div
                v-if="task.Messages?.length || task.Status === 'claimed'"
                class="q-my-md"
              >
                <small
                  >TASK DISCUSSION · {{ task.Messages?.length || 0 }} /
                  32</small
                >
                <div
                  v-for="(note, index) in task.Messages"
                  :key="index"
                  class="q-my-sm"
                >
                  <b>{{ note.From ? 'Client · ' + note.From : 'Operator' }}</b>
                  ·
                  {{ new Date(note.At).toLocaleString() }}
                  <details v-if="note.Artifact">
                    <summary>{{ note.Artifact }}.txt</summary>
                    <pre
                      style="white-space: pre-wrap; overflow-wrap: anywhere"
                      >{{ note.Text }}</pre>
                    <q-btn
                      flat
                      dense
                      no-caps
                      color="primary"
                      label="Save text file"
                      @click="saveArtifact(note)"
                    />
                  </details>
                  <p
                    v-else
                    style="white-space: pre-wrap; overflow-wrap: anywhere"
                  >
                    {{ note.Text }}
                  </p>
                </div>
                <template
                  v-if="
                    task.Status === 'claimed' && !(task.Messages?.length >= 32)
                  "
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
                  <div v-if="task.Choices?.length" class="destinations">
                    <button
                      v-for="c in task.Choices"
                      :key="c"
                      :aria-pressed="results[task.ID] === c"
                      @click="results[task.ID] = c"
                    >
                      {{ c }}
                    </button>
                  </div>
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
                    <details
                      v-for="previous in preceding(task)"
                      :key="previous.ID"
                    >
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
                    nodes[task.To]?.Sessions?.some(
                      (s) => s.ID === task.SessionID,
                    )
                  "
                  no-caps
                  flat
                  label="View session"
                  @click="emit('inspect', task, false)"
                />
                <details
                  v-if="
                    role === 'owner' &&
                    task.Supervisor &&
                    task.Status === 'failed' &&
                    !task.Previous?.length
                  "
                >
                  <summary>Retry failed review</summary>
                  <p>
                    Check the previous run for changes first. This sends the
                    same request to {{ task.Supervisor.Tool }} on
                    {{ task.To }} with profile {{ task.Supervisor.Profile }}.
                    Charges may apply.
                  </p>
                  <q-btn
                    dense
                    no-caps
                    color="primary"
                    label="Retry once"
                    :disable="busy || !connected"
                    @click="change('retry-review', task.ID, task.SessionID)"
                  />
                </details>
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
      </div>
    </div>
  </section>
</template>
<style scoped>
.supervisor {
  max-width: 760px;
  margin: 12px auto;
  padding: 0;
}
.supervisor > .q-toggle {
  display: flex;
  width: fit-content;
}
.supervisor p {
  color: var(--muted);
  font-size: 13px;
  margin: 6px 0 10px;
}
.supervisor .destinations button[aria-pressed='true'] {
  color: var(--hd-c-link);
  background: color-mix(in srgb, var(--hd-c-link) 14%, transparent);
  border-color: var(--hd-c-link);
}
.review-target {
  display: grid;
  gap: 8px;
  margin-bottom: 12px;
}
.review-target .destinations small {
  min-width: 60px;
}
.review-target summary {
  cursor: pointer;
  padding: 5px 0;
}
.review-target details .destinations {
  margin-top: 5px;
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
.pass {
  display: contents;
}
.delegations.queue-page {
  padding: 0;
  background: none;
  box-shadow: none;
  border: 0;
  container-type: inline-size;
}
.queue-page h1 {
  margin: 0;
}
.delegation-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
  align-items: start;
  gap: 14px;
  margin-top: 12px;
}
.task-queue,
.task-detail {
  min-width: 0;
}
.task-queue,
.task-detail article,
.compose {
  background: var(--hd-c-surface);
  border: 1px solid var(--line);
  border-radius: 12px;
}
.task-queue {
  overflow: auto;
  max-height: calc(100dvh - 145px);
}
.task-queue .q-field,
.task-queue p {
  margin: 10px 12px;
}
.task-queue button,
.destinations button {
  color: inherit;
  background: none;
  border: 0;
  cursor: pointer;
  font: inherit;
  text-align: left;
}
.buckets,
.destinations,
.task-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.buckets {
  padding: 0 8px 6px;
  gap: 2px;
}
.buckets button,
.destinations button {
  border-radius: 8px;
  padding: 7px 9px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.destinations button {
  border: 1px solid var(--line);
}
.buckets span,
.task-row small,
.task-meta small,
.route-line,
.destinations small {
  font-size: 12px;
  color: var(--muted);
  text-transform: none;
  letter-spacing: normal;
}
.task-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 4px 8px;
  width: 100%;
  padding: 11px 14px;
}
.task-queue .task-row {
  border-top: 1px solid var(--line);
  font-size: 14px;
}
.task-row.unread b:before {
  content: '';
  display: inline-block;
  width: 7px;
  height: 7px;
  background: var(--hd-c-link);
  margin-right: 7px;
  border-radius: 50%;
}
.task-row b,
.task-row small {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.task-row span,
.task-row small:last-child {
  text-align: right;
  font-size: 12px;
}
.task-row .attention,
.task-meta strong {
  color: var(--hd-c-link);
}
.task-queue button:hover,
.destinations button:hover {
  background: var(--hd-c-bg);
}
.task-queue button[aria-pressed='true'],
.destinations button[aria-pressed='true'] {
  background: color-mix(in srgb, var(--hd-c-link) 11%, transparent);
}
.task-row[aria-pressed='true'] {
  box-shadow: inset 3px 0 var(--hd-c-link);
}
.destinations button[aria-pressed='true'] {
  border-color: var(--hd-c-link);
}
.task-detail .task-list {
  margin: 0;
}
.task-detail article,
.compose {
  padding: 14px;
}
.task-meta {
  justify-content: space-between;
}
.task-detail h2 {
  font-size: 17px;
  line-height: 1.45;
  margin: 8px 0 4px;
  white-space: pre-wrap;
}
.route-line {
  border-bottom: 1px solid var(--line);
  padding-bottom: 10px;
  margin-bottom: 12px;
}
.destinations {
  margin-bottom: 10px;
}
.compose {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  width: 100%;
  margin: 0;
}
.compose > .q-btn {
  justify-self: start;
}
.compose > b,
.compose b {
  font-size: 17px;
}
.delegation-grid.solo {
  display: block;
  max-width: 680px;
  margin: 16px auto;
}
.back-list {
  display: none;
}
@container (max-width:740px) {
  .delegation-grid {
    display: block;
  }
  .task-queue {
    max-height: none;
  }
  .detail-open .task-queue,
  .delegation-grid:not(.detail-open) .task-detail {
    display: none;
  }
  .back-list {
    display: inline-flex;
    margin-bottom: 8px;
  }
  .task-row {
    padding: 10px;
    grid-template-columns: minmax(0, 1fr) minmax(0, max-content);
  }
  .task-row b {
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .task-row small:last-child {
    max-width: 116px;
  }
  .buckets button {
    font-size: 12px;
    padding: 8px 5px;
  }
}
</style>
