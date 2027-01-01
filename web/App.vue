<script setup>
import TerminalRecording from './TerminalRecording.vue'
import AccessNotice from './AccessNotice.vue'
import { accessIssue, checkAccess, apiFetch } from './access.js'
import EmptyState from './EmptyState.vue'
import RunVitals from './RunVitals.vue'
import { placement } from './placement.js'
import { providerIssue, sessionDiagnostic } from './providerIssue.js'
import { onUnmounted, provide } from 'vue'
import { snapshots } from './transcripts.js'
function expireSnapshots() {
  try {
    snapshots(localStorage)
  } catch {
    // Dashboard access does not require local storage.
  }
}
expireSnapshots()
const expiryTimer = setInterval(expireSnapshots, 60000)
onUnmounted(() => clearInterval(expiryTimer))
import { withinRoot, projectPresets, projectRoleIssue } from './workspaces.js'
import ClaudeSessions from './ClaudeSessions.vue'
import CodexThreads from './CodexThreads.vue'
import CommandPalette from './CommandPalette.vue'
import Dictation from './Dictation.vue'
import { profileDefaults } from './profileDefaults.js'
import { harnessOptions } from './harnessOptions.js'
import TranscriptDialog from './TranscriptDialog.vue'
import { useChatHistory } from './chatHistory.js'
import { mergeReplay } from './replay.js'
import AttachmentTray from './AttachmentTray.vue'
import PromptImage from './PromptImage.vue'
import PromptFile from './PromptFile.vue'
import { ref, computed, watch, nextTick, shallowRef } from 'vue'
import { Notify } from 'quasar'
import Settings from './Settings.vue'
import { tracksBudget } from './notificationRoutes.js'
import { notificationBatch } from './notificationBatch.js'
import { preferences, syncAppearance, backgroundAlert } from './preferences.js'
import Analytics from './Analytics.vue'
import SessionHistory from './History.vue'
import LimitEditor from './LimitEditor.vue'
import SessionUsage from './SessionUsage.vue'
import { recordUsage } from './resources.js'
import PermissionCard from './PermissionCard.vue'
import { codexResumePicker } from './chat.js'
import { chatAction } from './chatCommands.js'
import SessionChat from './SessionChat.vue'
import AccountAccess from './AccountAccess.vue'
import SavedConnections from './SavedConnections.vue'
import OfflineSummary from './OfflineSummary.vue'
import Overview from './Overview.vue'
import Activity from './Activity.vue'
import Delegations from './Delegations.vue'
import ProviderAvatar from './ProviderAvatar.vue'
import WorkspaceIcon from './WorkspaceIcon.vue'
import WorkspacePicker from './WorkspacePicker.vue'
import WorkspaceGit from './WorkspaceGit.vue'
import WorkspaceNav, { links } from './WorkspaceNav.vue'
import Profiles from './Profiles.vue'
import ProfileLogin from './ProfileLogin.vue'
import Clients from './Clients.vue'
syncAppearance()
const fleetUsage = ref([])
function readConversation() {
  const match = /^#sessions\/([a-zA-Z0-9_-]+)\/([a-zA-Z0-9_-]+)$/.exec(
    location.hash,
  )
  return match ? { client: match[1], id: match[2] } : null
}
const focusRoute = ref(readConversation())
const focused = computed(() => !!focusRoute.value && !!nodes.value)
function followRoute() {
  const target = focusRoute.value
  if (!target || !nodes.value) return
  if (nodes.value[target.client] && name.value !== target.client)
    choose(nodes.value[target.client])
  name.value = target.client
  id.value = target.id
}
function showConversation(client, session) {
  location.hash = 'sessions/' + client + '/' + session
  focusRoute.value = { client, id: session }
  page.value = 'Sessions'
  split.value = false
  followRoute()
}
function readPage() {
  if (readConversation()) return 'Sessions'
  if (location.hash === '#new-session') return 'New session'
  return (
    links.find(([label]) => location.hash === '#' + label.toLowerCase())?.[0] ||
    'Overview'
  )
}
const page = ref(readPage())
const inSessions = computed(() => page.value === 'Sessions')
window.addEventListener('hashchange', () => {
  focusRoute.value = readConversation()
  page.value = readPage()
  followRoute()
})
const profileIssue = ref(null)
function checkAffectedProfile(client, tool, profile) {
  if (!nodes.value?.[client]) return
  choose(nodes.value[client])
  profileIssue.value = { tool, profile }
  navigate('Profiles')
}
function skipNavigation() {
  const target = document.getElementById('workspace-content')
  target?.focus({ preventScroll: true })
  window.scrollTo(0, 0)
}
watch(page, (p) => {
  if (p !== 'Profiles') profileIssue.value = null
  if (p !== 'Clients') pairing.value = false
  window.scrollTo(0, 0)
})
const pairing = ref(false)
const noSessions = computed(
  () =>
    !Object.values(nodes.value || {}).some(
      (n) => n.Sessions?.length || n.LoadedCodex?.Threads?.length,
    ),
)
function navigate(label) {
  pairing.value = label === 'Pair'
  if (pairing.value) label = 'Clients'
  focusRoute.value = null
  page.value = label
  location.hash = label.toLowerCase().replace(' ', '-')
}
function jump(item) {
  switch (item.kind) {
    case 'Page':
      return navigate(item.label)
    case 'Workflow':
      return delegations.value.showWorkflow(item.id)
    case 'Project':
      return delegations.value.showProject(item.id)
    default:
      if (nodes.value?.[item.client]) return openClient(item.client, item.id)
  }
}
function supervise() {
  navigate('Supervision')
  delegations.value.configure(name.value, job.value.ID)
}
async function openClient(client, session, launch) {
  choose(nodes.value[client])
  if (session && !launch) return showConversation(client, session)
  if (launch) {
    tool.value = launch.tool
    profile.value = launch.profile
    workDir.value = launch.workDir || ''
    cpuLimit.value = String(launch.limits?.CPUPercent || '')
    memoryLimit.value = String(launch.limits?.MemoryMiB || '')
    id.value = ''
  }
  if (launch) {
    navigate('New session')
    if (launch.defaults) {
      await nextTick()
      applyDefaults()
    }
    return
  }
  navigate('Sessions')
  await nextTick()
  document.querySelector('.session-panel').scrollIntoView({ block: 'nearest' })
}
const key = ref(''),
  nodes = ref(null),
  name = ref(''),
  id = ref(''),
  tool = ref(''),
  profile = ref('default'),
  error = ref(''),
  screen = ref()
const node = computed(() => nodes.value?.[name.value])
const job = computed(() => node.value?.Sessions?.find((s) => s.ID === id.value))
watch(
  () => job.value?.ID,
  () => {
    if (job.value?.OneShot) view.value = 'Chat'
  },
)
// Show the newest turn of each branch, keeping a directly opened ancestor accessible.
const sessionTabs = computed(() => {
  const sessions = node.value?.Sessions || []
  const parents = new Set(
    sessions.filter((s) => s.OneShot && s.Parent).map((s) => s.Parent),
  )
  return sessions.filter((s) => s.ID === id.value || !parents.has(s.ID))
})
const strip = ref()
watch(
  [name, id, inSessions, () => job.value?.ID],
  () => {
    if (!inSessions.value) return
    const bar = strip.value
    const tab = bar?.querySelector('[aria-pressed=true]')
    if (tab)
      bar.scrollLeft = tab.offsetLeft - (bar.clientWidth - tab.offsetWidth) / 2
  },
  { flush: 'post' },
)
const view = ref('Terminal')
try {
  if (localStorage.getItem('synaxis.sessionView') === 'Chat')
    view.value = 'Chat'
} catch {
  /* Storage may be disabled. */
}
const chat = computed(
  () => job.value && job.value.Tool !== 'Shell' && view.value === 'Chat',
)
const conversations = ref(new Map())
provide('conversationDrafts', conversations)
const conversation = computed(() =>
  conversations.value.get(JSON.stringify([name.value, id.value])),
)
// Prompt text is tab-local. Do not persist it with session settings.
const prompts = ref(new Map())
function visitChat(client, session) {
  if (focused.value) return showConversation(client, session)
  if (!nodes.value?.[client]) return
  if (client !== name.value) choose(nodes.value[client])
  id.value = session
}
function rememberPrompt(client, session, text, image) {
  const cache = prompts.value
  cache.set(JSON.stringify([client, session]), {
    text,
    attached: Array.isArray(image) ? image.length > 0 : !!image,
    files: Array.isArray(image) ? image : [],
  })
  if (cache.size > 30) cache.delete(cache.keys().next().value)
}
const {
  turns: recordedTurns,
  state: historyState,
  reload: loadHistory,
} = useChatHistory(() => {
  const s = job.value
  if (
    !s?.OneShot ||
    !chat.value ||
    !node.value?.Online ||
    !node.value.ChatHistory ||
    accessRole.value !== 'owner' ||
    !key.value
  )
    return ''
  const start = s.ChatSaved || s.Recovered ? s.ID : s.Parent
  return start ? JSON.stringify([name.value, start]) : ''
}, api)
const thread = computed(() => {
  const rows = []
  let s = job.value
  const seen = new Set()
  while (s?.OneShot && !seen.has(s.ID)) {
    seen.add(s.ID)
    const stored = recordedTurns.value.get(s.ID)
    rows.unshift({
      id: s.ID,
      prompt:
        stored?.prompt ??
        prompts.value.get(JSON.stringify([name.value, s.ID]))?.text,
      files: prompts.value.get(JSON.stringify([name.value, s.ID]))?.files,
      raw: stored?.raw ?? s.Output,
      truncated: !stored && s.Offset > 0,
      recovered: s.Recovered && s.CanContinue,
      interrupted: s.Status === 'interrupted',
      finished: s.Status !== 'running',
      parent: s.Parent,
    })
    if (!s.Parent) break
    s = node.value.Sessions.find((x) => x.ID === s.Parent)
  }
  let parent = rows[0]?.parent
  while (parent && !seen.has(parent) && recordedTurns.value.has(parent)) {
    seen.add(parent)
    const earlier = recordedTurns.value.get(parent)
    rows.unshift(earlier)
    parent = earlier.parent
  }
  return rows
})
const rendered = ref('')
const pickingConversation = computed(
  () =>
    job.value?.Tool === 'Codex' &&
    !job.value.OneShot &&
    codexResumePicker(rendered.value),
)
function switchView(mode) {
  view.value = mode
  try {
    localStorage.setItem('synaxis.sessionView', mode)
  } catch {
    /* In-memory preference only. */
  }
  if (mode === 'Terminal' && inSessions.value) nextTick(() => terminal?.focus())
}
const connected = ref(false)
const watchNext = ref(false)
const delegations = ref()
const runTask = ref(null)
const tools = computed(() =>
  runTask.value
    ? (node.value?.TaskTools || []).filter((t) => t !== 'Shell')
    : node.value?.Tools || [],
)
const selectedBase = ref(null)
function chooseStageDirectory(path, source, head) {
  workDir.value = path
  selectedBase.value = head ? { source, head } : null
}
const sources = computed(() => {
  const stage = runTask.value?.Workflow
  if (!stage || !node.value?.CanHandoff) return []
  return (delegations.value?.tasks || [])
    .filter(
      (t) =>
        t.Workflow?.ID === stage.ID &&
        t.Workflow.Number < stage.Number &&
        t.Status === 'completed' &&
        t.Handoff?.Head,
    )
    .sort((a, b) => b.Workflow.Number - a.Workflow.Number)
})
async function inspectTask(task, launch) {
  const destination = nodes.value?.[task.To]
  if (!destination) return
  choose(destination)
  if (launch) {
    const defaults = task.Assignment
    if (defaults && !destination.TaskTools?.includes(defaults.Tool))
      return Notify.create(
        'The assigned harness is unavailable on this client.',
      )
    runTask.value = task
    tool.value = defaults?.Tool || tools.value[0] || ''
    profile.value = defaults?.Profile || 'default'
    workDir.value =
      defaults?.WorkDir ||
      (sources.value.length === 1 && sources.value[0].To === task.To
        ? sources.value[0].Handoff.Repository
        : '') ||
      ''
    await nextTick()
    if (defaults && canRunOnce.value) {
      oneShot.value = true
      model.value = defaults.Model || ''
    }
    id.value = ''
    navigate('New session')
  } else {
    id.value = task.SessionID
    navigate('Sessions')
    await nextTick()
    document.querySelector('.session-panel').scrollIntoView()
  }
}
const reviewTools = ref(false)
const nativeCodex = ref(true)
const useACP = ref(true)
const canStreamCodex = computed(
  () =>
    !runTask.value &&
    tool.value === 'Codex' &&
    !!node.value?.Host?.Options?.Codex?.AppServer,
)
const modeChoice = ref(null),
  prompt = ref(''),
  model = ref(''),
  effort = ref('Default')
const canRunOnce = computed(
  () =>
    node.value?.CanRunOnce &&
    node.value.TaskTools?.includes(tool.value) &&
    tool.value !== 'Shell',
)
// Keep delegated launches opt-in. Older clients and non-streaming Hermes
// still need their native terminal unless a single prompt is requested.
const oneShot = computed({
  get: () =>
    tool.value === 'Synaxis'
      ? true
      : (modeChoice.value ??
        (!runTask.value &&
          !!canRunOnce.value &&
          (['Codex', 'Claude Code'].includes(tool.value) ||
            (tool.value === 'Hermes' && !!node.value?.HermesStream)))),
  set: (value) => {
    modeChoice.value = value
  },
})
const openMode = ref(''),
  providerID = ref('')
const canOpen = computed(
  () =>
    node.value?.CanOpenProvider &&
    !runTask.value &&
    (['Codex', 'Claude Code'].includes(tool.value) ||
      (tool.value === 'Hermes' && node.value.CanResumeHermes)),
)
const openOptions = computed(() => [
  { label: 'New conversation', value: '' },
  { label: 'Resume conversation', value: 'resume' },
  ...(!oneShot.value && tool.value !== 'Hermes'
    ? [
        { label: 'Browse provider sessions', value: 'agents' },
        ...(tool.value === 'Claude Code'
          ? [{ label: 'Attach background session', value: 'attach' }]
          : []),
      ]
    : []),
])
const validOpen = computed(() => {
  if (!openMode.value) return true
  if (!canOpen.value) return false
  if (tool.value === 'Hermes')
    return /^(?:[0-9]{8}_[0-9]{6}_[a-zA-Z0-9_-]{4,64}|local-[0-9a-f]{64}|[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12})$/.test(
      providerID.value,
    )
  if (openMode.value === 'attach')
    return /^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,47}$/.test(providerID.value)
  return (
    (!providerID.value && !oneShot.value) ||
    /^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(providerID.value)
  )
})
watch([name, tool, profile, runTask, oneShot], () => {
  openMode.value = ''
})
watch(openMode, () => {
  providerID.value = ''
})
const origin = location.origin
const retryStage = ref(false)
const eligibleRetry = computed(
  () =>
    !!runTask.value?.Workflow &&
    !runTask.value.Previous?.length &&
    !selectedBase.value &&
    oneShot.value &&
    canRunOnce.value &&
    node.value?.CanReportIssues &&
    (tool.value !== 'Hermes' || node.value.HermesStream),
)
watch([runTask, tool, profile, eligibleRetry], () => {
  retryStage.value = false
})
const selectedDefaults = computed(() =>
  profileDefaults(node.value, tool.value, profile.value),
)
function applyDefaults() {
  const d = selectedDefaults.value
  if (!d || runTask.value) return
  if ((d.MemoryMiB || d.CPUPercent) && !node.value.LimitMode)
    return Notify.create('Resource limits unavailable on this client.')
  if ((d.Model || d.Effort) && !canRunOnce.value)
    return Notify.create('Structured chat unavailable on this client.')
  cpuLimit.value = String(d.CPUPercent || '')
  memoryLimit.value = String(d.MemoryMiB || '')
  model.value = d.Model || ''
  effort.value = d.Effort || 'Default'
  if (model.value || d.Effort) oneShot.value = true
}
const options = computed(() =>
  harnessOptions(node.value, tool.value, profile.value),
)
const attachments = ref([])
async function projectFiles(project, file) {
  const response = await apiFetch(
    '/auth/files/' +
      encodeURIComponent(project) +
      (file ? '?id=' + encodeURIComponent(file.ID) : ''),
    { headers: { Authorization: 'Bearer ' + key.value }, cache: 'no-store' },
  )
  if (!response.ok) throw Error()
  return file ? new File([await response.blob()], file.Name) : response.json()
}
const picture = ref('')
const readingImage = ref(false)
const imageEnabled = computed(
  () =>
    oneShot.value &&
    !runTask.value &&
    ((canStreamCodex.value && nativeCodex.value) ||
      (tool.value === 'Claude Code' &&
        node.value?.Host?.Options?.['Claude Code']?.ImageStream)),
)
const canAttach = computed(
  () =>
    node.value?.CanAttach &&
    oneShot.value &&
    !runTask.value &&
    (imageEnabled.value ||
      ['Codex', 'Synaxis'].includes(tool.value) ||
      (tool.value === 'Hermes' &&
        node.value.HermesACP &&
        useACP.value &&
        !model.value)),
)
watch([name, tool, profile, page, imageEnabled, canAttach], () => {
  picture.value = ''
  attachments.value = []
  readingImage.value = false
})
const validRun = computed(
  () =>
    !readingImage.value &&
    validOpen.value &&
    (!oneShot.value ||
      (canRunOnce.value &&
        options.value.efforts.includes(effort.value) &&
        (!model.value ||
          /^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$/.test(model.value)) &&
        (runTask.value ||
          (prompt.value.trim() &&
            new TextEncoder().encode(prompt.value).length <= 4096)))),
)
function recoverText(text) {
  if (starting.value || runTask.value || !oneShot.value) return
  const draft = [prompt.value, 'Prior conversation for reference:\n' + text]
    .filter(Boolean)
    .join('\n\n')
  if (new TextEncoder().encode(draft).length > 4096)
    return Notify.create(
      'Draft exceeds 4096 bytes. Filter to fewer lines or shorten the existing prompt.',
    )
  prompt.value = draft
}
function resetRun() {
  picture.value = ''
  attachments.value = []
  readingImage.value = false
  nativeCodex.value = true
  reviewTools.value = false
  modeChoice.value = null
  prompt.value = ''
  model.value = ''
  effort.value = 'Default'
}
watch(tool, resetRun)
const workDir = ref('')
watch(
  [workDir, runTask],
  () => {
    selectedBase.value = null
  },
  { flush: 'sync' },
)
const customProfile = ref(false)
const profileChoices = computed(() => [
  ...new Set([
    ...(tool.value === 'Synaxis' ? [] : ['default']),
    ...(node.value?.Machine?.Profiles?.[tool.value] || []),
  ]),
])
watch([name, tool, page], () => {
  customProfile.value = false
  if (
    tool.value === 'Synaxis' &&
    page.value === 'New session' &&
    !runTask.value?.Assignment &&
    !profileChoices.value.includes(profile.value)
  )
    profile.value = profileChoices.value[0] || ''
})
function setProfile(p) {
  profile.value = p
  customProfile.value = false
}
const starting = ref(false)
const presets = computed(() =>
  projectPresets(delegations.value?.projects || [], node.value),
)
async function usePreset({ role, project }) {
  if (projectRoleIssue(role, node.value)) return
  if (prompt.value.trim() || starting.value || runTask.value) return
  tool.value = role.Tool
  profile.value = role.Profile
  workDir.value = role.WorkDir || ''
  await nextTick()
  if (canRunOnce.value) {
    oneShot.value = true
    model.value = role.Model || ''
    prompt.value = [project.Goal, project.Instructions]
      .filter(Boolean)
      .join('\n\n')
  }
}
const validDir = computed(
  () =>
    !workDir.value ||
    (node.value?.CanSetWorkDir &&
      workDir.value.startsWith('/') &&
      withinRoot(workDir.value, node.value?.LaunchRoot) &&
      !/[\0\r\n]/.test(workDir.value) &&
      new TextEncoder().encode(workDir.value).length <= 4096),
)
async function prepareRole(role, project) {
  if (projectRoleIssue(role, nodes.value[role.Client])) return
  await openClient(role.Client, null, {
    tool: role.Tool,
    profile: role.Profile,
    workDir: role.WorkDir,
  })
  await usePreset({ role, project })
}
const launchBlocked = computed(() => {
  const n = node.value
  if (n?.Update?.Draining || n?.Update?.Pending)
    return 'This client is preparing an update.'
  if (n?.Capacity?.Drain)
    return 'This client is draining. Resume launches in Clients.'
  if (
    n?.Capacity &&
    (n.Sessions || []).filter((s) => s.Status === 'running').length >=
      n.Capacity.Limit
  )
    return 'This client is at its session limit.'
  return ''
})
const canRetry = computed(() => {
  const session = job.value
  return (
    online(node.value) &&
    !launchBlocked.value &&
    !!session?.OneShot &&
    !prompts.value.get(JSON.stringify([name.value, session.ID]))?.attached &&
    session.Status !== 'running' &&
    !starting.value &&
    !conversation.value?.pending &&
    node.value.Machine?.Profiles?.[session.Tool]?.includes(session.Profile) &&
    node.value.TaskTools?.includes(session.Tool) &&
    (!session.OneShot.Review || node.value.CanReview)
  )
})
function openBranch(client, parent, next, text) {
  rememberPrompt(client, next, text)
  advanceConversation(client, parent, next)
}
function advanceConversation(client, previous, next) {
  if (name.value !== client || id.value !== previous || !inSessions.value)
    return
  id.value = next
}
async function resumeHermesTerminal() {
  if (!job.value?.CanResumeTerminal || launchBlocked.value || starting.value)
    return
  const client = name.value,
    parent = id.value
  starting.value = true
  try {
    const next = await api({
      Action: 'start',
      Node: client,
      Parent: parent,
      Open: 'interactive',
    })
    if (name.value === client && id.value === parent && inSessions.value) {
      advanceConversation(client, parent, next)
      switchView('Terminal')
    }
  } catch (e) {
    Notify.create(e.message)
  } finally {
    starting.value = false
  }
}
async function retryPrompt() {
  if (!canRetry.value) return
  const { ID, Tool, Profile, WorkDir, OneShot, Limits } = job.value
  const client = name.value
  const Input = prompts.value.get(JSON.stringify([client, ID]))?.text
  if (!Input) return
  starting.value = true
  try {
    const next = await api({
      Action: 'start',
      Node: client,
      Tool,
      Profile,
      WorkDir,
      OneShot,
      TimeoutMinutes: job.value.TimeoutMinutes,
      Limits,
      Input,
    })
    rememberPrompt(client, next, Input)
    advanceConversation(client, ID, next)
  } catch (e) {
    Notify.create(e.message)
  } finally {
    starting.value = false
  }
}
async function preparePrompt(text) {
  const s = job.value
  if (!s || !online(node.value))
    return Notify.create('Connect the original client to prepare this prompt.')
  await openClient(name.value, null, {
    tool: s.Tool,
    profile: s.Profile,
    workDir: s.WorkDir,
    limits: s.Limits,
  })
  await nextTick()
  oneShot.value = true
  timeoutMinutes.value = String(s.TimeoutMinutes || '')
  useACP.value = !!s.OneShot.ACP
  nativeCodex.value = !!s.OneShot.Native
  reviewTools.value = !!s.OneShot.Review
  model.value = s.OneShot.Model || ''
  effort.value = s.OneShot.Effort || 'Default'
  prompt.value = text
}
const captions = ref({})
function codexLabel(client, j) {
  return captions.value[client]?.[j?.Profile + '/' + j?.CodexThread]
}
const opening = ref(false)
async function prepareCodex(row, client = name.value) {
  const machine = nodes.value[client]
  if (!online(machine) || opening.value) return
  const existing = machine.Sessions?.find(
    (s) =>
      s.CodexThread === row.ID &&
      s.Profile === row.Profile &&
      s.Status === 'running',
  )
  if (existing) return showConversation(client, existing.ID)
  if (!machine.CanJoinCodex)
    return Notify.create(
      'Update the Synaxis client to open this conversation directly.',
    )
  opening.value = true
  try {
    const session = await api({
      Action: 'start',
      Node: client,
      Tool: 'Codex',
      Profile: row.Profile,
      Open: 'join',
      Conversation: row.ID,
    })
    view.value = 'Terminal'
    showConversation(client, session)
  } catch (e) {
    Notify.create(e.message)
  } finally {
    opening.value = false
  }
}
function newSession() {
  if (node.value) choose(node.value)
  navigate('New session')
}
const timeoutMinutes = ref('')
const validTimeout = computed(
  () =>
    !timeoutMinutes.value ||
    (node.value?.CanTimeRuns &&
      /^[1-9][0-9]*$/.test(timeoutMinutes.value) &&
      Number(timeoutMinutes.value) <= 10080),
)
const cpuLimit = ref(''),
  memoryLimit = ref('')
const hasLimits = computed(() => !!(cpuLimit.value || memoryLimit.value))
const limitsValid = computed(
  () =>
    !hasLimits.value ||
    (['watchdog', 'cgroup'].includes(node.value?.LimitMode) &&
      [
        [cpuLimit.value, 102400],
        [memoryLimit.value, 16777216],
      ].every(
        ([raw, max]) =>
          raw === '' || (/^[1-9][0-9]*$/.test(raw) && Number(raw) <= max),
      )),
)
function describeLimits(l) {
  if (!l?.Mode) return '—'
  return [
    l.Mode === 'watchdog' ? 'Stop thresholds' : 'Kernel limits',
    l.CPUPercent && l.CPUPercent + '% CPU',
    l.MemoryMiB && l.MemoryMiB + ' MiB',
  ]
    .filter(Boolean)
    .join(' · ')
}
const alertState = computed(() => node.value?.Alerts?.[id.value] || '')
const online = (n) => connected.value && n?.Online
const attention = computed(() =>
  Object.values(nodes.value || {})
    .filter(online)
    .flatMap((n) =>
      (n.Sessions || [])
        .filter((s) => n.Activity?.[s.ID]?.Attention)
        .map((s) => ({ client: n.Name, session: s })),
    ),
)
const expanded = computed(
    () =>
      ['History', 'Analytics', 'Factory', 'Projects'].includes(page.value) ||
      (tracksBudget(preferences) &&
        delegations.value?.projects.some(
          (p) => !p.Archived && p.BudgetUSD > 0,
        )),
  ),
  history = ref({}),
  historyReady = ref(false),
  historyError = ref('')
const rows = computed(() =>
  Object.entries(history.value)
    .flatMap(([client, list]) =>
      (list || []).map((row) => ({
        ...row,
        client,
        status:
          row.Status === 'running' && !online(nodes.value?.[client])
            ? 'unconfirmed'
            : row.Status,
      })),
    )
    .sort((a, b) => Date.parse(b.FirstSeen) - Date.parse(a.FirstSeen)),
)
const lifecycle = computed(() =>
  JSON.stringify(
    Object.values(nodes.value || {}).map((n) => [
      n.Name,
      n.HistoryError,
      n.Alerts,
      n.Labels,
      (n.Sessions || []).map((s) => [
        s.ID,
        s.Status,
        n.Activity?.[s.ID]?.Latest?.End,
      ]),
    ]),
  ),
)
async function hostMetrics(name, signal) {
  const res = await apiFetch('/history?metrics=' + encodeURIComponent(name), {
    headers: { Authorization: 'Bearer ' + key.value },
    signal,
  })
  if (!res.ok) throw Error()
  return res.json()
}
const historyVersion = ref(0)
watch(
  [expanded, connected, lifecycle, historyVersion],
  async ([visible, live], _, cleanup) => {
    historyReady.value = false
    if (!visible || !live) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const response = await apiFetch('/history', {
        headers: { Authorization: 'Bearer ' + key.value },
        signal: controller.signal,
      })
      if (!response.ok) throw Error()
      const snapshot = await response.json()
      if (controller.signal.aborted) return
      history.value = snapshot
      historyReady.value = true
      historyError.value = ''
    } catch (e) {
      if (!controller.signal.aborted)
        historyError.value = 'Unable to load session history.'
    }
  },
)
const accessRole = ref('owner')
watch(
  () =>
    JSON.stringify(
      Object.values(nodes.value || {})
        .filter(
          (n) => n.Online && n.CanJoinCodex && n.LoadedCodex?.Threads?.length,
        )
        .map((n) => [
          n.Name,
          n.LoadedCodex.Threads.map((t) => [t.Profile, t.ID, t.Updated]),
        ]),
    ),
  async (raw, _, cleanup) => {
    let stale = false
    cleanup(() => {
      stale = true
    })
    const next = {}
    if (accessRole.value === 'owner')
      await Promise.all(
        JSON.parse(raw).map(async ([client]) => {
          try {
            next[client] = JSON.parse(
              await api({ Action: 'codex-captions', Node: client }),
            )
          } catch {
            /* Offline or an older server. */
          }
        }),
      )
    if (!stale) captions.value = next
  },
)
function signIn(token, role = 'owner') {
  accessRole.value = role
  if (connecting) return
  key.value = token
  connect()
}
async function signOut() {
  try {
    await apiFetch('/auth/logout', {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + key.value },
      signal: AbortSignal.timeout(3000),
    })
  } catch {
    // Drop this tab's in-memory session even when the server is unreachable.
  } finally {
    location.reload()
  }
}
const runtime = shallowRef(null)
const terminalError = ref(false)
const recorder = ref(null)
const embeddedAndroid = /Android.*; wv\)/.test(navigator.userAgent)
let loadingTerminal = false
async function loadTerminal() {
  if (loadingTerminal || runtime.value) return
  loadingTerminal = true
  terminalError.value = false
  try {
    runtime.value = await import('./sessionTerminal.js')
  } catch {
    terminalError.value = true
  } finally {
    loadingTerminal = false
  }
}
let terminal,
  offset = 0,
  selected = '',
  queue = Promise.resolve(),
  connecting = false
async function api(command) {
  if (accessRole.value !== 'owner')
    throw Error('This action requires the owner account.')
  const res = await apiFetch('/api', {
    headers: {
      Authorization: 'Bearer ' + key.value,
      ...(command.Image || command.Attachments?.length
        ? { 'X-Synaxis-Image': '1' }
        : {}),
    },
    method: 'POST',
    body: JSON.stringify(command),
  })
  if (
    !res.ok &&
    [
      'start-rollout',
      'stop-rollout',
      'update-client',
      'update-harness',
    ].includes(command.Action) &&
    res.status === 409
  ) {
    const reason = await res.text()
    throw Error(
      reason.trim().slice(0, 180) ||
        'The client state changed. Review the selection.',
    )
  }
  if (!res.ok)
    throw Error(
      res.status === 401
        ? 'Access denied. Sign in again.'
        : res.status === 503
          ? 'Control plane switching. Check the session before retrying.'
          : 'Command rejected · check client and profile',
    )
  return res.text()
}
function adjust(Field, Value) {
  send('adjust', '', { Field, Value })
}
const split = ref(false)
watch(id, (newID) => {
  if (
    focused.value &&
    newID &&
    name.value === focusRoute.value.client &&
    newID !== focusRoute.value.id
  ) {
    focusRoute.value = { client: name.value, id: newID }
    window.history.replaceState(
      window.history.state,
      '',
      '#sessions/' + name.value + '/' + newID,
    )
  }
})
const touchKeys = [
  ['Esc', 'Esc (Escape)', '\x1b'],
  ['Tab', 'Tab', '\t'],
  ['←', 'Left arrow', 'D'],
  ['↑', 'Up arrow', 'A'],
  ['↓', 'Down arrow', 'B'],
  ['→', 'Right arrow', 'C'],
  ['Enter', 'Enter', '\r'],
]
function pressKey(key) {
  if (
    chat.value ||
    !terminal ||
    job.value?.Status !== 'running' ||
    job.value.OneShot ||
    !online(node.value)
  )
    return
  const input = /^[ABCD]$/.test(key)
    ? (terminal.modes.applicationCursorKeysMode ? '\x1bO' : '\x1b[') + key
    : key
  send('input', input)
}
function fitTerminal() {
  const container = screen.value
  const width = container
    ?.querySelector('.xterm-screen')
    ?.getBoundingClientRect().width
  if (!terminal || !width) return
  const css = getComputedStyle(container)
  const space =
    container.clientWidth -
    parseFloat(css.paddingLeft) -
    parseFloat(css.paddingRight) -
    18
  const cols = Math.max(
    24,
    Math.min(240, Math.floor(space / (width / terminal.cols))),
  )
  if (cols !== terminal.cols) adjust('columns', cols)
}
// Only refit on local pane changes. Other dashboards can report different widths.
let fitTimer
function scheduleFit() {
  clearTimeout(fitTimer)
  fitTimer = setTimeout(() => {
    if (
      document.visibilityState === 'visible' &&
      document.hasFocus() &&
      inSessions.value &&
      !chat.value &&
      online(node.value) &&
      node.value.CanAdjust &&
      job.value?.Status === 'running' &&
      !job.value.OneShot &&
      accessRole.value === 'owner'
    )
      fitTerminal()
  }, 180)
}
watch(
  screen,
  (el, old, cleanup) => {
    if (!el) return
    const observer = new ResizeObserver(scheduleFit)
    observer.observe(el)
    cleanup(() => {
      observer.disconnect()
      clearTimeout(fitTimer)
    })
  },
  { flush: 'post' },
)
watch([id, name, inSessions, chat], scheduleFit, { flush: 'post' })
onUnmounted(() => clearTimeout(fitTimer))
function send(Action, Input = '', Adjustment) {
  if (
    !online(node.value) ||
    (Action === 'start' &&
      (launchBlocked.value ||
        starting.value ||
        !validRun.value ||
        !validTimeout.value ||
        !limitsValid.value ||
        !validDir.value))
  )
    return
  if (Action === 'start') starting.value = true
  const command = {
    Action,
    Adjustment,
    TimeoutMinutes:
      Action === 'start' && timeoutMinutes.value
        ? Number(timeoutMinutes.value)
        : undefined,
    Open: (Action === 'start' && openMode.value) || undefined,
    Conversation:
      (Action === 'start' && openMode.value && providerID.value) || undefined,
    WorkDir: Action === 'start' ? workDir.value : undefined,
    RetryStage: Action === 'start' && eligibleRetry.value && retryStage.value,
    TaskID: Action === 'start' ? runTask.value?.ID : undefined,
    SourceTask:
      Action === 'start' && runTask.value
        ? selectedBase.value?.source?.ID
        : undefined,
    BaseCommit:
      Action === 'start' && runTask.value
        ? selectedBase.value?.head
        : undefined,
    Limits:
      Action === 'start' && hasLimits.value
        ? {
            Mode: node.value.LimitMode,
            CPUPercent: Number(cpuLimit.value),
            MemoryMiB: Number(memoryLimit.value),
          }
        : undefined,
    Watch:
      Action === 'watch'
        ? alertState.value !== 'watching'
        : Action === 'start' && node.value.Pushover && watchNext.value,
    Attachments:
      Action === 'start' && canAttach.value && attachments.value.length
        ? attachments.value
        : undefined,
    Image:
      (Action === 'start' && imageEnabled.value && picture.value) || undefined,
    OneShot:
      Action === 'start' && oneShot.value
        ? {
            Model:
              tool.value === 'Synaxis'
                ? node.value.Machine?.APIModels?.[profile.value]
                : model.value,
            ACP:
              (tool.value === 'Hermes' &&
                node.value.HermesACP &&
                !model.value &&
                !runTask.value &&
                useACP.value) ||
              undefined,
            Native: (canStreamCodex.value && nativeCodex.value) || undefined,
            Review:
              reviewTools.value &&
              (tool.value === 'Claude Code' ||
                (canStreamCodex.value && nativeCodex.value)) &&
              !!node.value.CanReview,
            Effort:
              effort.value === 'Default' ||
              ['Hermes', 'Synaxis'].includes(tool.value)
                ? ''
                : effort.value,
          }
        : undefined,
    Input:
      Action === 'start' && oneShot.value && !runTask.value
        ? prompt.value
        : Input,
    Node: name.value,
    ID: id.value,
    Tool: tool.value,
    Profile: profile.value,
  }
  const request = queue.then(async () => {
    const result = await api(command)
    if (command.OneShot && !command.TaskID)
      rememberPrompt(
        command.Node,
        result,
        command.Input,
        command.Image || command.Attachments,
      )
    if (
      Action === 'start' &&
      name.value === command.Node &&
      page.value === 'New session'
    ) {
      if (runTask.value?.ID === command.TaskID) runTask.value = null
      id.value = result
      if (command.OneShot) {
        view.value = 'Chat'
        resetRun()
      }
      if (!command.OneShot) view.value = 'Terminal'
      openMode.value = ''
      showConversation(command.Node, result)
      watchNext.value = false
    }
  })
  queue = request
    .catch((e) => Notify.create(e.message))
    .finally(() => {
      if (Action === 'start') starting.value = false
    })
  return request
}
function freshChat() {
  return {
    draft: '',
    picture: '',
    turns: [],
    pending: false,
    attachments: [],
    outbox: [],
    paused: false,
    pins: [],
    reviewed: [],
    library: [],
    checkpoints: [],
    parallel: [],
    vault: null,
    keepFiles: false,
    sentFiles: [],
  }
}
// Persist only explicitly unlocked conversations. Sending consumes the
// queued entry before dispatch. Restoring never enables automatic delivery.
watch(
  () =>
    [...conversations.value]
      .filter(([, s]) => s.vault)
      .map(([id, s]) => [
        id,
        s.vault,
        JSON.stringify({
          draft: s.draft,
          queue: s.outbox,
          attachments: s.attachments,
          keepFiles: s.keepFiles,
          sentFiles: s.keepFiles ? s.sentFiles : [],
        }),
      ]),
  (rows, old = []) => {
    for (const [id, store, raw] of rows) {
      if (old.some(([k, v, data]) => k === id && store === v && data === raw))
        continue
      const row = JSON.parse(raw)
      store
        .save(
          id,
          row.draft ||
            row.queue.length ||
            row.attachments.length ||
            row.keepFiles
            ? row
            : null,
        )
        .catch((e) => {
          if (e.message.startsWith('Storage changed'))
            for (const s of conversations.value.values())
              if (s.vault === store) s.vault = null
          Notify.create('Draft not saved. ' + e.message)
        })
    }
  },
)
// Only dispatch an explicitly queued prompt while its original conversation
// is still visible. Remove it before the request so ambiguous failures never replay.
watch(
  () => [
    job.value?.CanContinue,
    conversation.value,
    conversation.value?.paused,
    conversation.value?.attachments.length,
    conversation.value?.picture,
    job.value?.Status,
    node.value && online(node.value),
    conversation.value?.outbox.length,
    chat.value,
    conversation.value?.pending,
    launchBlocked.value,
    inSessions.value,
    conversation.value?.draft,
    connected.value,
  ],
  (_, [, previous]) => {
    const state = conversation.value
    if (previous !== state && previous?.outbox.length) previous.paused = true
    if (
      !connected.value ||
      !inSessions.value ||
      !chat.value ||
      !online(node.value)
    ) {
      if (state?.outbox.length) state.paused = true
      return
    }
    if (
      state?.paused ||
      !chat.value ||
      !online(node.value) ||
      !state?.outbox.length ||
      state.pending ||
      state.draft ||
      state.attachments.length ||
      state.picture ||
      launchBlocked.value ||
      !job.value?.CanContinue ||
      job.value.Status !== 'exited'
    )
      return
    state.draft = state.outbox.shift()
    submitChat()
  },
  { flush: 'post' },
)
async function submitChat() {
  if (pickingConversation.value) return
  const state = conversation.value
  if (
    !chat.value ||
    !online(node.value) ||
    (job.value.OneShot
      ? launchBlocked.value || !job.value.CanContinue
      : job.value.Status !== 'running') ||
    state.pending
  )
    return
  const text = state.draft
  const action = chatAction(
    job.value,
    text,
    state.picture || state.attachments.length,
  )
  if (action.error) return Notify.create(action.error)
  if (action.fresh !== undefined) {
    state.draft = ''
    return preparePrompt(action.fresh)
  }
  if (action.choose) {
    state.draft = '/model '
    return
  }
  if (action.model !== undefined) {
    state.nextModel = action.model
    state.draft = ''
    return
  }
  if (!text.trim()) return
  if (
    /[\x00-\x09\x0b-\x1f\x7f-\x9f]/.test(text) ||
    new TextEncoder().encode(text).length > 4096
  )
    return Notify.create('Use plain text up to 4096 bytes.')
  if (job.value.OneShot) {
    const client = name.value,
      parent = id.value
    state.pending = true
    try {
      const next = await api({
        Action: 'start',
        Node: client,
        Parent: parent,
        NextModel: state.nextModel,
        NextEffort: state.nextEffort,
        Image: state.picture || undefined,
        Attachments: state.attachments.length ? state.attachments : undefined,
        Input: text,
      })
      rememberPrompt(client, next, text, state.picture || state.attachments)
      const child = freshChat()
      for (const field of [
        'outbox',
        'paused',
        'pins',
        'reviewed',
        'library',
        'checkpoints',
        'parallel',
        'vault',
      ])
        child[field] = state[field]
      if (state.vault && state.keepFiles) {
        child.keepFiles = true
        child.sentFiles = [...state.sentFiles, ...state.attachments].slice(-8)
        while (
          child.sentFiles.reduce((n, f) => n + f.Data.length, 0) >
          1280 * 1024
        )
          child.sentFiles.shift()
        state.keepFiles = false
        state.sentFiles = []
      }
      state.outbox = []
      conversations.value.set(JSON.stringify([client, next]), child)
      state.attachments = []
      delete state.nextModel
      delete state.nextEffort
      state.picture = ''
      state.draft = ''
      advanceConversation(client, parent, next)
    } catch (e) {
      state.paused = true
      Notify.create(e.message)
    } finally {
      state.pending = false
    }
    return
  }
  const multiline = text.includes('\n')
  if (multiline && !terminal?.modes.bracketedPasteMode)
    return Notify.create(
      'This session only supports single-line chat messages.',
    )
  const message = multiline ? '\x1b[200~' + text + '\x1b[201~' : text
  const before = rendered.value
  state.pending = true
  try {
    await send('input', message + '\r')
    state.turns.push({ before, text })
    if (state.turns.length > 30) state.turns.shift()
    state.draft = ''
  } catch {
    // The shared command queue reports errors. Keep the draft for retry.
  } finally {
    state.pending = false
  }
}
const suggested = computed(() => {
  if (
    !connected.value ||
    runTask.value ||
    starting.value ||
    prompt.value ||
    workDir.value ||
    modeChoice.value === true ||
    timeoutMinutes.value ||
    cpuLimit.value ||
    memoryLimit.value
  )
    return
  return placement(nodes.value, node.value, tool.value, profile.value)
})
function chooseSuggested() {
  const next = suggested.value
  if (!next || next.name === name.value) return
  const n = nodes.value[next.name]
  name.value = n.Name
  id.value = ''
  watchNext.value = preferences.pushover && !!n.Pushover
}
// Keep an unsent draft only on explicit picker changes. Navigation and
// delegated launches must still clear the previous session's inputs.
async function changeLaunchTarget(n, t) {
  if (starting.value) return
  const draft = prompt.value
  const structured = modeChoice.value
  if (n !== node.value) choose(n)
  if (t && tools.value.includes(t)) tool.value = t
  await nextTick()
  prompt.value = draft
  modeChoice.value = canRunOnce.value ? structured : null
}
function choose(n) {
  resetRun()
  runTask.value = null
  workDir.value = ''
  timeoutMinutes.value = cpuLimit.value = memoryLimit.value = ''
  watchNext.value = preferences.pushover && !!n.Pushover
  profile.value = 'default'
  name.value = n.Name
  tool.value = n.Tools?.[0] || ''
  id.value = n.Sessions?.at(-1)?.ID || ''
}
function receive(data) {
  const notices = notificationBatch(preferences)
  for (const n of Object.values(data)) {
    const old = nodes.value?.[n.Name]
    const raised = n.HostWarnings?.filter(
      (k) => !old?.HostWarnings?.includes(k),
    )
    if (n.Online && raised?.length)
      notices.add('pressure', n.Name + ' · High ' + raised.join(', '))
    if (old && old.Online !== n.Online)
      notices.add(
        'connections',
        n.Name + (n.Online ? ' reconnected' : ' went offline'),
      )
    for (const s of n.Sessions || []) {
      const prior = old?.Sessions?.find((o) => o.ID === s.ID)
      if (s.Permission && prior?.Permission?.ID !== s.Permission.ID)
        notices.add(
          'permissions',
          n.Name +
            (s.Permission.Question
              ? ' · Question from Hermes'
              : ' · Tool permission requested'),
        )
      if (n.Activity?.[s.ID]?.Attention && !old?.Activity?.[s.ID]?.Attention)
        notices.add(
          'quiet',
          n.Name +
            ' · ' +
            s.Tool +
            (n.Activity[s.ID].PossibleInput
              ? ' may be waiting for input. Check Terminal.'
              : ' has been quiet. Check the session.'),
        )
      if (s.Status !== 'running' && prior?.Status === 'running')
        notices.add('exits', n.Name + ' · ' + s.Tool + ' · ' + s.Status)
      s.samples = recordUsage(prior?.samples, s, n)
      const chunk = atob(s.Output || '')
      Object.assign(s, mergeReplay(prior, s, chunk))
    }
  }
  notices.flush(Notify.create, backgroundAlert, navigate)
  // The new leader starts empty. Keep previous sessions visibly offline
  // until each client supplies its own authoritative snapshot.
  for (const [client, old] of Object.entries(nodes.value || {})) {
    if (!Object.hasOwn(data, client)) data[client] = { ...old, Online: false }
  }
  for (const sessionKey of conversations.value.keys()) {
    const [owner, session] = JSON.parse(sessionKey)
    if (!data[owner]?.Sessions?.some((s) => s.ID === session))
      conversations.value.delete(sessionKey)
  }
  const total = { CPU: 0, RSS: 0, Status: 'running' }
  let latest = 0
  for (const client of Object.values(data)) {
    if (!client.Online) continue
    latest = Math.max(latest, Date.parse(client.Seen) || 0)
    for (const s of client.Sessions || [])
      if (s.Status === 'running') {
        total.CPU += s.CPU
        total.RSS += s.RSS
      }
  }
  if (latest)
    fleetUsage.value = recordUsage(fleetUsage.value, total, {
      Online: true,
      Seen: new Date(latest).toISOString(),
    })
  nodes.value = data
  if (focusRoute.value) followRoute()
  else if (!node.value && Object.keys(data).length)
    choose(Object.values(data)[0])
}

let disconnect,
  lastConnectionProbe = 0
watch(accessIssue, (issue) => {
  if (issue) {
    disconnect?.()
    connected.value = false
    if (issue === 'account') {
      // Revocation and expiry share the same signal. Remove the protected
      // dashboard immediately even while the notice is on screen.
      key.value = ''
      nodes.value = null
      conversations.value.clear()
      prompts.value.clear()
      picture.value = ''
      attachments.value = []
      error.value = ''
    }
  } else if (key.value) {
    connect()
  } else {
    location.reload()
  }
})
function connect() {
  if (connecting || accessIssue.value) return
  connecting = true
  const url = new URL('/events', location.href)
  url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
  const socket = new WebSocket(url)
  let timeout, reconnect
  disconnect = () => {
    clearTimeout(timeout)
    clearTimeout(reconnect)
    socket.onclose = socket.onmessage = socket.onopen = null
    socket.close()
    connecting = false
  }
  function heartbeat() {
    clearTimeout(timeout)
    timeout = setTimeout(() => {
      socket.onclose = null
      socket.onmessage = null
      socket.close()
      retry()
    }, 8000)
  }
  function retry() {
    clearTimeout(timeout)
    connected.value = false
    error.value = 'Connection lost. Reconnecting…'
    if (navigator.onLine && Date.now() - lastConnectionProbe > 15000) {
      lastConnectionProbe = Date.now()
      void checkAccess()
    }
    reconnect = setTimeout(() => {
      connecting = false
      connect()
    }, 1000)
  }
  heartbeat()
  socket.onopen = () => socket.send(JSON.stringify(key.value))
  socket.onmessage = ({ data }) => {
    heartbeat()
    connected.value = true
    lastConnectionProbe = 0
    error.value = ''
    receive(JSON.parse(data))
  }
  socket.onclose = ({ code }) => {
    clearTimeout(timeout)
    if (code === 4001 && nodes.value) {
      accessIssue.value = 'account'
      return
    }
    if (code === 4001 || !nodes.value) {
      if (code !== 4001) void checkAccess()
      connected.value = false
      connecting = false
      nodes.value = null
      conversations.value.clear()
      prompts.value.clear()
      picture.value = ''
      attachments.value = []
      error.value =
        code === 4001
          ? 'Access denied. Sign in again.'
          : 'Unable to connect. Try again.'
    } else retry()
  }
}

watch(
  [job, name, id, inSessions, runtime, chat],
  () => {
    const s = job.value
    const sessionKey = s ? JSON.stringify([name.value, s.ID]) : ''
    if (selected !== sessionKey) {
      rendered.value = ''
      if (s && s.Tool !== 'Shell' && !conversations.value.has(sessionKey))
        conversations.value.set(sessionKey, freshChat())
      terminal?.dispose()
      terminal = null
      selected = sessionKey
    }
    if (s?.OneShot && chat.value && !terminal) return
    if (s && (inSessions.value || terminal)) {
      if (!runtime.value) {
        if (!terminalError.value) loadTerminal()
        return
      }
      if (!terminal) {
        terminal = new runtime.value.Terminal({
          cols: s.Columns >= 24 && s.Columns <= 240 ? s.Columns : 100,
          rows: 30,
          fontSize: 13,
          theme: {
            background: '#101e29',
            foreground: '#e0e8ef',
            cursor: '#69e0bf',
          },
        })
        terminal.open(screen.value)
        scheduleFit()
        const instance = terminal
        if (s.Tool !== 'Shell' && !s.OneShot)
          terminal.onWriteParsed(() => {
            if (instance !== terminal) return
            const buffer = instance.buffer.active
            const lines = []
            for (
              let i = Math.max(0, buffer.length - 300);
              i < buffer.length;
              i++
            ) {
              const line = buffer.getLine(i)
              const trim = !buffer.getLine(i + 1)?.isWrapped
              if (line.isWrapped && lines.length)
                lines[lines.length - 1] += line.translateToString(trim)
              else lines.push(line.translateToString(trim))
            }
            rendered.value = lines.join('\n').trimEnd()
          })
        offset = s.Offset
        const owner = name.value
        terminal.onData((input) => {
          if (
            !s.OneShot &&
            name.value === owner &&
            job.value?.ID === s.ID &&
            job.value.Status === 'running'
          )
            send('input', input)
        })
        nextTick(() => {
          if (!chat.value) terminal?.focus()
        })
      }
      if (s.Columns >= 24 && s.Columns <= 240 && terminal.cols !== s.Columns)
        terminal.resize(s.Columns, 30)
      if (offset < s.Offset) {
        recorder.value?.gap()
        terminal.reset()
        offset = s.Offset
      }
      if (offset < s.Offset + s.Output.length) {
        const fresh = s.Output.slice(offset - s.Offset)
        const bytes = Uint8Array.from(fresh, (c) => c.charCodeAt(0))
        recorder.value?.write(bytes, terminal.cols, terminal.rows)
        terminal.write(bytes)
      }
      offset = s.Offset + s.Output.length
    }
  },
  { flush: 'post' },
)
watch(
  [() => !!nodes.value, focused, page],
  ([signedIn, conversation, name]) => {
    document.title = signedIn
      ? (conversation ? 'Conversation' : name) + ' · Synaxis'
      : 'Synaxis'
  },
  { immediate: true },
)
</script>
<template>
  <div :class="{ workspace: nodes, focused, 'access-screen': !nodes }">
    <AccessNotice
      :draft="
        page === 'New session' ? prompt : inSessions ? conversation?.draft : ''
      "
    />
    <a
      v-if="nodes && !focused"
      href="#workspace-content"
      class="skip-navigation"
      @click.prevent="skipNavigation"
      >Skip to content</a
    >
    <WorkspaceNav
      v-if="nodes && !focused"
      :page="page === 'New session' ? 'Sessions' : page"
      :connected="connected"
      :pending="delegations?.pending"
    />
    <header v-if="!focused">
      <template v-if="nodes">
        <strong v-if="accessRole !== 'owner'">{{ accessRole }}</strong>
        <div class="crumb">
          Workspace <span> › </span> <strong>{{ page }}</strong>
        </div>
        <span v-if="!connected" role="status">Reconnecting…</span>
        <q-btn
          v-if="connected && delegations?.decisionCount && page !== 'Approvals'"
          color="primary"
          no-caps
          dense
          flat
          :label="'Review decisions · ' + delegations.decisionCount"
          @click="navigate('Approvals')"
        />
        <CommandPalette
          :page="page"
          :nodes="nodes"
          :flows="delegations?.workflows"
          :projects="delegations?.projects"
          @select="jump"
        />
        <q-btn flat no-caps label="Sign out" @click="signOut" />
      </template>
      <template v-else
        ><b><span>⠿</span> Synaxis</b> Control plane</template
      >
    </header>
    <section v-if="!nodes" class="access-panel">
      <AccountAccess @connect="signIn" />
      <SavedConnections />
      <OfflineSummary />
    </section>
    <p v-if="error" class="text-negative text-center" role="alert">
      {{ error }}
    </p>
    <p
      class="text-negative text-center"
      v-if="Object.values(nodes || {}).some((n) => n.HistoryError)"
    >
      Session history could not be saved. Check the server storage.
    </p>
    <Overview
      id="workspace-content"
      role="main"
      aria-label="Overview"
      tabindex="-1"
      :owner="accessRole === 'owner'"
      :captions="captions"
      @prepare-codex="(r) => prepareCodex(r, r.client)"
      v-if="nodes && page === 'Overview'"
      :nodes="nodes"
      :connected="connected"
      @open="openClient"
      :samples="fleetUsage"
      :items="delegations?.inbox || []"
      :pending="delegations?.pending || 0"
      @inbox="delegations?.openMessage($event)"
      @launch="newSession"
      @navigate="navigate"
    />
    <main
      v-if="nodes"
      v-show="page !== 'Overview'"
      :id="page === 'Overview' ? undefined : 'workspace-content'"
      :aria-label="focused ? 'Conversation' : page"
      tabindex="-1"
    >
      <Settings
        :nodes="nodes"
        :connected="connected"
        :owner-token="accessRole === 'owner' ? key : undefined"
        v-if="page === 'Settings'"
        :view="view"
        @view="switchView"
        :pushover="Object.values(nodes).some((n) => n.Pushover)"
      />
      <Profiles
        :initial-issue="profileIssue"
        @pair="navigate('Pair')"
        :owner="accessRole === 'owner'"
        :initial-client="name"
        :api="api"
        v-if="page === 'Profiles'"
        :nodes="nodes"
        :connected="connected"
        @open="openClient"
      />
      <Clients
        :metrics="hostMetrics"
        :pair="pairing"
        @profiles="
          (client) => {
            choose(nodes[client])
            navigate('Profiles')
          }
        "
        :owner-token="accessRole === 'owner' ? key : undefined"
        :api="api"
        v-if="page === 'Clients'"
        :nodes="nodes"
        :connected="connected"
        @open="openClient"
      />
      <div
        class="launch"
        v-if="page === 'New session' && Object.keys(nodes).length"
      >
        <div class="row justify-between items-center">
          <h1>{{ runTask ? 'Run delegated task' : 'New session' }}</h1>
          <q-btn
            flat
            no-caps
            label="Cancel"
            @click="navigate(runTask ? 'Delegations' : 'Sessions')"
          />
        </div>
        <section>
          <div class="pick" role="group" aria-label="Client">
            <b>Machine</b>
            <div>
              <button
                v-for="n in nodes"
                :key="n.Name"
                :aria-pressed="n.Name === name"
                :disabled="!!runTask || starting || !online(n)"
                @click="n.Name !== name && changeLaunchTarget(n, tool)"
              >
                <WorkspaceIcon
                  art="monitor"
                  :size="28"
                  :color="online(n) ? '#1789ba' : '#687689'"
                /><span
                  >{{ n.Name
                  }}<small>{{ online(n) ? 'Online' : 'Offline' }}</small></span
                >
              </button>
            </div>
          </div>
          <q-btn
            v-if="suggested && suggested.name !== name"
            flat
            no-caps
            :label="
              'Use ' +
              suggested.name +
              ' · ' +
              suggested.free +
              ' free slots in this group'
            "
            @click="chooseSuggested"
          />
          <p v-if="!node">Waiting for a client to connect…</p>
          <template v-else>
            <details v-if="!runTask && presets.length">
              <summary>Load project role</summary>
              <div class="pick">
                <div>
                  <button
                    v-for="r in presets"
                    :key="r.project.ID + '-' + r.role.Role"
                    :disabled="r.disable || !!prompt.trim() || starting"
                    @click="usePreset(r)"
                  >
                    {{ r.label }}<span v-if="r.reason"> · {{ r.reason }}</span>
                  </button>
                </div>
              </div>
              <p v-if="prompt.trim()">Clear the prompt to load another role.</p>
            </details>
            <template v-if="runTask">
              <b>Destination · {{ runTask.To }}</b>
              <p style="white-space: pre-wrap; overflow-wrap: anywhere">
                {{ runTask.Description }}
              </p>
              <q-btn
                flat
                no-caps
                label="Back to normal session"
                @click="runTask = null"
              />
            </template>
            <div class="pick" role="group" aria-label="Harness">
              <b>Harness</b>
              <div>
                <button
                  v-for="t in tools"
                  :key="t"
                  :aria-pressed="tool === t"
                  @click="changeLaunchTarget(node, t)"
                >
                  <ProviderAvatar :tool="t" :size="28" />{{
                    t === 'Synaxis' ? 'Synaxis API' : t
                  }}
                </button>
              </div>
            </div>
            <div class="pick" role="group" aria-label="Profile">
              <b>Profile</b>
              <div>
                <button
                  v-for="p in profileChoices"
                  :key="p"
                  :aria-pressed="profile === p && !customProfile"
                  @click="setProfile(p)"
                >
                  {{ p }}
                </button>
                <button
                  v-if="tool !== 'Synaxis'"
                  :aria-pressed="
                    customProfile || !profileChoices.includes(profile)
                  "
                  @click="customProfile = true"
                >
                  Other profile
                </button>
              </div>
            </div>
            <q-input
              v-if="
                tool !== 'Synaxis' &&
                (customProfile || !profileChoices.includes(profile))
              "
              outlined
              dense
              label="Profile"
              v-model="profile"
              maxlength="48"
              hint="Use letters, digits, - or _" />
            <div v-if="selectedDefaults && !runTask">
              <p v-if="selectedDefaults.Description">
                {{ selectedDefaults.Description }}
              </p>
              <q-btn
                flat
                dense
                color="primary"
                no-caps
                label="Apply profile defaults"
                @click="applyDefaults"
              />
            </div>
            <div
              v-if="canRunOnce && !runTask && tool !== 'Synaxis'"
              class="pick"
              role="group"
              aria-label="Session mode"
            >
              <b>Start in</b>
              <div>
                <button :aria-pressed="oneShot" @click="oneShot = true">
                  {{
                    tool === 'Hermes' && !node.HermesStream
                      ? 'Run one prompt and exit'
                      : 'Structured chat'
                  }}
                </button>
                <button :aria-pressed="!oneShot" @click="oneShot = false">
                  Terminal
                </button>
              </div>
            </div>
            <q-toggle
              v-if="canRunOnce && runTask && tool !== 'Synaxis'"
              v-model="oneShot"
              label="Use one-shot options" />
            <p v-if="node.Machine?.Links?.[tool]?.[profile]">
              {{ node.Machine.Links[tool][profile] }} · Uses your existing
              {{ tool }} account.
            </p>
            <p v-else-if="['Codex', 'Claude Code', 'Hermes'].includes(tool)">
              {{ profile || 'This profile' }} uses separate Synaxis credentials.
              Select a linked profile to use the machine’s existing sign-in.
            </p>
            <template v-if="canOpen">
              <div class="pick" role="group" aria-label="Conversation">
                <b>Conversation</b>
                <div>
                  <button
                    v-for="o in openOptions"
                    :key="o.value"
                    :aria-pressed="openMode === o.value"
                    @click="openMode = o.value"
                  >
                    {{ o.label }}
                  </button>
                </div>
              </div>
              <ClaudeSessions
                v-if="
                  node.ClaudeList &&
                  tool === 'Claude Code' &&
                  profile &&
                  ['resume', 'attach'].includes(openMode)
                "
                :key="JSON.stringify([name, profile, openMode])"
                :client="name"
                :profile="profile"
                :mode="openMode"
                :api="api"
                @select="providerID = $event"
              />
              <q-input
                v-if="openMode === 'resume' || openMode === 'attach'"
                dense
                outlined
                v-model.trim="providerID"
                :label="
                  openMode === 'attach'
                    ? 'Claude background ID'
                    : tool === 'Hermes'
                      ? 'Hermes session ID'
                      : oneShot
                        ? 'Conversation UUID'
                        : 'Conversation UUID (optional)'
                "
                :error="!validOpen"
                :error-message="
                  openMode === 'attach'
                    ? 'Enter the background session ID.'
                    : tool === 'Hermes'
                      ? 'Enter an explicit Hermes session ID.'
                      : 'Enter a provider conversation UUID.'
                "
              />
              <p v-if="openMode === 'resume'">
                Use the original workspace. Close other writers first.
                {{
                  oneShot || providerID || tool === 'Hermes'
                    ? 'The provider loads its saved context.'
                    : 'Leave the ID blank to choose a conversation in the terminal.'
                }}
              </p>
              <p v-if="openMode === 'agents' || openMode === 'attach'">
                Requires a CLI with {{ openMode }} support. Controls and
                monitoring apply to the connected terminal. Background agents
                may continue after disconnect.
              </p>
            </template>
            <template v-if="eligibleRetry">
              <q-toggle
                v-model="retryStage"
                label="Retry this stage once after a rate limit"
              />
              <p v-if="retryStage">
                The same prompt can run again in this workspace 5–15 minutes
                after a rate-limit failure. Partial changes may remain.
                Additional charges may apply.
              </p>
            </template>
            <template v-if="oneShot">
              <p v-if="tool === 'Synaxis'">
                {{
                  node.Machine?.APIModels?.[profile] || 'Choose an API profile'
                }}
                · Structured chat · Up to six previous exchanges in context
              </p>
              <details
                v-else
                class="model-options"
                :open="!!model || effort !== 'Default'"
              >
                <summary>
                  Model and reasoning
                  <span
                    >{{ model || 'Harness default' }}
                    {{ effort === 'Default' ? '' : '· ' + effort }}</span
                  >
                </summary>
                <q-input
                  outlined
                  dense
                  label="Model (optional)"
                  v-model="model"
                  maxlength="128"
                  hint="Leave blank to use the harness default."
                />
                <template
                  v-for="[label, choices] in [
                    [
                      options.catalogue ? 'Profile models' : 'CLI suggestions',
                      options.models,
                    ],
                    ['Recent on this profile', options.recent],
                  ]"
                  :key="label"
                >
                  <div
                    v-if="choices.length"
                    class="row items-center q-gutter-xs"
                    role="group"
                    :aria-label="label"
                  >
                    <small>{{ label }}</small>
                    <q-btn
                      v-for="choice in choices"
                      :key="choice"
                      dense
                      no-caps
                      outline
                      color="primary"
                      :label="choice"
                      :aria-pressed="model === choice"
                      @click="model = model === choice ? '' : choice"
                      style="max-width: 100%; overflow-wrap: anywhere"
                    />
                  </div>
                </template>
                <div
                  class="pick"
                  role="group"
                  aria-label="Reasoning effort"
                  v-if="options.efforts.length > 1 || effort !== 'Default'"
                >
                  <b>Reasoning effort</b>
                  <div>
                    <button
                      v-for="e in options.efforts"
                      :key="e"
                      :aria-pressed="e === effort"
                      @click="effort = e"
                    >
                      {{ e }}
                    </button>
                  </div>
                </div>
              </details>
              <q-toggle
                v-if="
                  tool === 'Hermes' &&
                  oneShot &&
                  node.HermesACP &&
                  !model &&
                  !runTask
                "
                v-model="useACP"
                label="Interactive Hermes chat and approvals"
              />
              <details v-if="canStreamCodex" class="model-options">
                <summary>
                  Streaming and approvals
                  <span>{{
                    nativeCodex
                      ? reviewTools
                        ? 'Review requests'
                        : 'Streaming'
                      : 'CLI'
                  }}</span>
                </summary>
                <q-toggle
                  v-model="nativeCodex"
                  label="Stream replies with Codex App Server"
                />
                <q-toggle
                  v-if="nativeCodex && node.CanReview"
                  v-model="reviewTools"
                  label="Review Codex permission requests"
                />
                <p v-if="nativeCodex" class="text-caption">
                  {{
                    reviewTools
                      ? 'Review requests within four minutes. Tool arguments are visible to connected operators.'
                      : 'Synaxis declines requests that require approval. Enable review to decide each request.'
                  }}
                </p>
              </details>
              <template v-if="tool === 'Claude Code' && node.CanReview">
                <q-toggle
                  v-model="reviewTools"
                  label="Review Claude permission requests"
                />
                <p v-if="reviewTools" class="text-caption">
                  Claude Code hooks send tool arguments to connected operators.
                  Review requests within four minutes. Existing provider
                  permissions still apply.
                </p>
              </template>
              <div v-if="!canStreamCodex || !nativeCodex" class="text-caption">
                Prompt passed as a command argument. Provider charges may apply.
                <span v-if="tool === 'Hermes' && !node.HermesStream"
                  >Hermes returns terminal text.</span
                >
              </div>
              <p v-if="!options.efforts.includes(effort)" class="text-negative">
                Choose a reasoning effort supported by this client.
              </p>
              <p v-else-if="!validRun && prompt.trim()" class="text-negative">
                Check the prompt length and model identifier.
              </p>
            </template>
            <q-input
              v-if="node.CanSetWorkDir || workDir"
              outlined
              dense
              label="Working directory"
              v-model="workDir"
              :placeholder="node.LaunchRoot || '/path/to/project'"
              :hint="
                node.LaunchRoot
                  ? 'Launch root · ' +
                    node.LaunchRoot +
                    ' · Leave blank to use this directory.'
                  : 'Absolute path on the client. Leave blank to use its launch directory.'
              "
              :error="!validDir"
              :error-message="
                node.LaunchRoot
                  ? 'Choose a visible folder within ' +
                    node.LaunchRoot +
                    ' without symlinks.'
                  : 'Enter an absolute path supported by this client, up to 4096 bytes.'
              " />
            <p v-else>
              This client uses its launch directory. Update the client to choose
              a different path.
            </p>
            <div
              v-if="
                runTask?.Workflow &&
                node.CanHandoff &&
                node.GitMode === 'worktree'
              "
            >
              <strong>Stage workspace</strong>
              <p>
                Choose a main repository, inspect Git and create a separate
                worktree for this stage. Only committed changes carry over.
              </p>
              <WorkspaceGit
                v-if="workDir && validDir"
                :key="JSON.stringify([runTask.ID, workDir])"
                :node="node"
                :online="online(node)"
                :path="workDir"
                :launch="runTask"
                :sources="sources"
                :api="api"
                @choose="chooseStageDirectory"
              />
            </div>
            <WorkspacePicker
              v-if="node.CanSetWorkDir"
              :key="name"
              v-model="workDir"
              :api="api"
              :node="node"
              :valid="validDir"
              :online="online(node)" />
            <details
              class="limits"
              :open="!!(cpuLimit || memoryLimit || timeoutMinutes || watchNext)"
            >
              <summary>
                Resources and alerts
                <span>{{
                  [
                    cpuLimit && cpuLimit + '% CPU',
                    memoryLimit && memoryLimit + ' MiB',
                    timeoutMinutes && timeoutMinutes + ' min',
                    watchNext && 'Notify on exit',
                  ]
                    .filter(Boolean)
                    .join(' · ')
                }}</span>
              </summary>
              <div class="limit-fields">
                <template v-if="node.LimitMode">
                  <small>{{
                    node.LimitMode === 'cgroup'
                      ? 'KERNEL LIMITS'
                      : 'STOP THRESHOLDS'
                  }}</small>
                  <q-input
                    outlined
                    dense
                    v-model="cpuLimit"
                    inputmode="numeric"
                    label="CPU (%)"
                  />
                  <q-input
                    outlined
                    dense
                    v-model="memoryLimit"
                    inputmode="numeric"
                    label="Memory (MiB)"
                  />
                  <div class="text-caption">
                    Blank means unrestricted. 100% CPU is one core.
                    {{
                      node.LimitMode === 'watchdog'
                        ? 'The client stops the process group after 3 high CPU samples or 2 high memory samples, taken every 2 seconds.'
                        : 'Linux throttles CPU. Exceeding the memory limit can kill processes.'
                    }}
                  </div>
                  <div v-if="!limitsValid" class="text-negative">
                    Use whole numbers from 1 to 102400% or 16777216 MiB.
                  </div>
                </template>
                <div v-else class="text-caption">
                  Resource limits unavailable on this client.
                </div>
                <q-input
                  v-if="node.CanTimeRuns"
                  outlined
                  dense
                  inputmode="numeric"
                  label="Runtime limit (minutes)"
                  v-model="timeoutMinutes"
                  :error="!validTimeout"
                  error-message="Choose 1 to 10080 minutes or leave blank."
                  hint="Applies to each run and follow-up. Leave blank for no time limit."
                />
                <q-toggle
                  v-if="node.Pushover"
                  v-model="watchNext"
                  label="Notify on exit"
                />
              </div>
            </details>
            <template v-if="oneShot">
              <q-input
                v-if="!runTask"
                outlined
                autogrow
                label="Prompt"
                v-model="prompt"
                maxlength="4096"
                hint="Do not include credentials."
              />
              <div v-if="!runTask" class="row items-start">
                <Dictation
                  :key="JSON.stringify(['voice', name, tool, profile])"
                  v-model="prompt"
                  :disabled="starting || !online(node)"
                />
                <TranscriptDialog
                  v-if="!runTask"
                  insert
                  :disabled="starting"
                  :key="JSON.stringify(['snapshot', name, tool, profile])"
                  @restore="recoverText"
                />
                <AttachmentTray
                  v-if="canAttach"
                  :images="imageEnabled"
                  :key="JSON.stringify([name, tool, profile])"
                  v-model="attachments"
                  :tool="tool"
                  :disabled="starting"
                  :projects="delegations?.projects"
                  :project-files="projectFiles"
                  @reading="readingImage = $event"
                />
                <PromptImage
                  v-else-if="imageEnabled"
                  :key="JSON.stringify(['image', name, tool, profile])"
                  v-model="picture"
                  :disabled="starting || readingImage"
                  @reading="readingImage = $event"
                />
                <PromptFile
                  :key="JSON.stringify([name, tool, profile])"
                  v-model="prompt"
                  :disabled="starting"
                />
              </div>
            </template>
            <div class="launch-footer">
              <div class="review">
                <strong
                  >{{ tool || 'No harness available' }} · {{ profile }} on
                  {{ name }}</strong
                >
                <div>
                  {{ workDir || node.LaunchRoot || 'Client launch directory' }}
                </div>
                <div v-if="selectedBase">
                  Required commit · {{ selectedBase.head.slice(0, 12) }}
                  <span v-if="selectedBase.source">
                    · Stage {{ selectedBase.source.Workflow.Number }}</span
                  >
                </div>
                <div v-if="launchBlocked" class="text-negative">
                  {{ launchBlocked }}
                </div>
                <div
                  v-if="
                    online(node) &&
                    oneShot &&
                    !runTask &&
                    !prompt.trim() &&
                    !launchBlocked
                  "
                  class="text-caption"
                >
                  Enter a prompt to start this conversation.
                </div>
                <div v-if="!online(node)" class="text-negative">
                  Waiting for the client to reconnect.
                </div>
              </div>
              <q-btn
                :loading="starting"
                unelevated
                no-caps
                color="primary"
                :label="runTask ? 'Run task on ' + runTask.To : 'Start session'"
                :disable="
                  !!launchBlocked ||
                  !validRun ||
                  !validTimeout ||
                  !validDir ||
                  !online(node) ||
                  !tools.includes(tool) ||
                  (tool === 'Synaxis' && !node.Machine?.APIModels?.[profile]) ||
                  (runTask && runTask.To !== name) ||
                  !/^[a-zA-Z0-9_-]{1,48}$/.test(profile) ||
                  !limitsValid
                "
                @click="send('start')"
              /></div
          ></template>
        </section>
      </div>
      <EmptyState
        v-if="
          (inSessions && noSessions) ||
          (page === 'New session' && !Object.keys(nodes).length)
        "
        title="No sessions yet"
        :message="
          Object.keys(nodes).length
            ? 'Choose a machine and harness to start your first conversation.'
            : 'Connect a machine to run a session.'
        "
        :action="
          Object.keys(nodes).length
            ? '+ New session'
            : accessRole === 'owner'
              ? 'Pair a client'
              : ''
        "
        @create="Object.keys(nodes).length ? newSession() : navigate('Pair')"
      />
      <div
        v-show="inSessions && !noSessions"
        class="session-panel"
        :class="{ comparing: split && job }"
      >
        <div class="session-head" v-if="!focused">
          <div class="session-title">
            <small
              >{{ name || 'Workspace' }}{{ job ? ' / ' + job.Tool : '' }}</small
            >
            <h1>
              {{
                job
                  ? node.Labels?.[job.ID]?.Title ||
                    codexLabel(name, job)?.Title ||
                    job.Tool + ' · ' + job.Profile
                  : 'Sessions'
              }}
            </h1>
          </div>
          <q-select
            v-if="node"
            outlined
            dense
            label="Client"
            :options="Object.keys(nodes)"
            :model-value="name"
            @update:model-value="choose(nodes[$event])"
          />
          <q-btn
            no-caps
            color="primary"
            label="+ New session"
            @click="newSession"
          />
        </div>
        <CodexThreads
          v-if="!focused && online(node) && node.LoadedCodex"
          :key="name"
          :inventory="node.LoadedCodex"
          :captions="captions[name]"
          :busy="opening"
          :client="name"
          :open="!job && !!node.LoadedCodex.Threads?.length"
          @prepare="prepareCodex"
        />
        <div v-if="!focused && attention.length" class="quiet-links">
          <small>NEEDS ATTENTION</small>
          <q-btn
            v-for="a in attention"
            :key="a.client + '/' + a.session.ID"
            dense
            flat
            no-caps
            :label="
              a.client + ' · ' + a.session.Tool + ' / ' + a.session.ID.slice(-4)
            "
            @click="
              inspectTask({ To: a.client, SessionID: a.session.ID }, false)
            "
          />
        </div>
        <section
          class="session-work"
          :class="{
            split: !focused && split && job,
            terminalView: job && !chat,
            noSession: !job,
          }"
        >
          <div class="session-toolbar" v-if="job || focused">
            <div v-if="focused" class="conversation-bar">
              <a href="#sessions">← Sessions</a>
              <div>
                <strong>{{
                  node?.Labels?.[id]?.Title ||
                  codexLabel(name, job)?.Title ||
                  job?.Tool ||
                  'Conversation'
                }}</strong><span>{{ name }} · {{ job?.Profile }}</span>
              </div>
            </div>
            <template v-if="job">
              <RunVitals
                v-if="
                  focused && (job.Status === 'running' || job.samples?.length)
                "
                :cpu="job.samples?.at(-1)?.cpu ?? job.CPU"
                :memory="job.samples?.at(-1)?.memory ?? job.RSS / 1024"
                :last="!online(node) || job.Status !== 'running'"
                :terminal-only="!!job.CodexThread"
              />

              <div
                v-if="job.Tool !== 'Shell'"
                role="group"
                aria-label="Session view"
                class="view-picker"
              >
                <button
                  v-for="mode in ['Terminal', 'Chat']"
                  :key="mode"
                  :aria-pressed="view === mode"
                  @click="switchView(mode)"
                >
                  {{ mode }}
                </button>
              </div>
              <span v-else>Terminal</span>
              <a
                class="open-conversation"
                v-if="!focused"
                :href="'#sessions/' + name + '/' + id"
                >Open conversation →</a
              >
              <div v-if="!focused" class="pane-tools">
                <button
                  v-if="
                    !chat &&
                    !job.OneShot &&
                    node?.CanAdjust &&
                    job.Status === 'running'
                  "
                  title="Fit width"
                  aria-label="Fit width"
                  :disabled="!online(node)"
                  @click="fitTerminal"
                >
                  <svg viewBox="0 0 24 24">
                    <path
                      d="M3 5v14M21 5v14M6 12h12m-9-3-3 3 3 3m6-6 3 3-3 3"
                    />
                  </svg>
                </button>
                <button
                  :aria-label="split ? 'Close split' : 'Split view'"
                  :title="split ? 'Close split' : 'Split view'"
                  :aria-pressed="split"
                  @click="split = !split"
                >
                  <svg viewBox="0 0 24 24">
                    <rect x="3" y="4" width="18" height="16" rx="3" />
                    <path d="M12 4v16" />
                  </svg>
                </button>
              </div>
              <strong
                :class="{ running: online(node) && job.Status === 'running' }"
                >{{
                  !online(node)
                    ? 'Offline'
                    : job.CanContinue && job.Status === 'exited'
                      ? 'Ready'
                      : job.Status
                }}</strong
              >
            </template>
          </div>
          <div
            v-if="!focused"
            class="session-tabs"
            role="group"
            aria-label="Client sessions"
            ref="strip"
          >
            <button
              v-for="s in sessionTabs"
              :key="s.ID"
              :aria-pressed="s.ID === id"
              @click="id = s.ID"
            >
              <i :class="{ up: online(node) && s.Status === 'running' }"></i
              >{{
                node.Labels?.[s.ID]?.Title ||
                codexLabel(name, s)?.Title ||
                (s.BranchedFrom ? '↳ ' : '') + s.Tool + ' / ' + s.Profile
              }}
              ·
              {{ s.ID.slice(-4) }}
            </button>
          </div>
          <div class="session-body">
            <PermissionCard
              v-if="job?.Permission"
              :key="job.Permission.ID"
              :session="job"
              :client="name"
              :online="online(node)"
              :api="api"
            />
            <div
              role="status"
              v-if="
                providerIssue(job?.ProviderIssue) ||
                sessionDiagnostic(job?.Diagnostic)
              "
              class="row items-center justify-between q-gutter-sm"
            >
              <span>
                {{ job.Tool }} · {{ job.Profile }} ·
                {{
                  sessionDiagnostic(job.Diagnostic) ||
                  providerIssue(job.ProviderIssue)
                }}
                <span
                  v-if="sessionDiagnostic(job.Diagnostic) && job.ProviderIssue"
                  >{{ providerIssue(job.ProviderIssue) }}</span
                >
              </span>
              <ProfileLogin
                v-if="
                  job.ProviderIssue === 'auth' &&
                  job.Tool !== 'Synaxis' &&
                  accessRole === 'owner' &&
                  node.CanProfileLogin
                "
                :key="JSON.stringify([name, job.Tool, job.Profile])"
                :api="api"
                :client="name"
                :tool="job.Tool"
                :profile="job.Profile"
                :linked="node.Machine?.Links?.[job.Tool]?.[job.Profile]"
                :disabled="!online(node) || node.Check?.State === 'checking'"
              />
            </div>
            <div v-if="job && !runtime && !(chat && job.OneShot)" role="status">
              <template v-if="terminalError">
                Could not load the terminal.
                <q-btn
                  flat
                  no-caps
                  label="Retry terminal"
                  @click="loadTerminal"
                />
              </template>
              <template v-else>Loading terminal…</template>
            </div>
            <div v-if="job && !chat" class="terminal-meta" :title="job.WorkDir">
              <span
                >{{ job.WorkDir || name }} · {{ job.Tool }} ·
                {{ job.Profile }}</span
              >
              <TerminalRecording
                v-if="
                  inSessions &&
                  runtime &&
                  accessRole === 'owner' &&
                  !job.OneShot &&
                  !embeddedAndroid
                "
                ref="recorder"
                :key="JSON.stringify([name, job.ID])"
                :columns="job.Columns"
                :running="job.Status === 'running'"
              />
            </div>
            <div class="console" ref="screen" v-show="job && !chat"></div>
            <div
              class="touch-keys"
              role="group"
              aria-label="Terminal keys"
              v-if="
                runtime && job?.Status === 'running' && !job.OneShot && !chat
              "
              :key="JSON.stringify([name, id])"
            >
              <q-btn
                v-for="[text, label, key] in touchKeys"
                :key="label"
                flat
                no-caps
                dense
                :label="text"
                :aria-label="label"
                :disable="!online(node)"
                @mousedown.prevent
                @click="pressKey(key)"
              />
            </div>
            <div
              v-if="job?.CanResumeTerminal"
              class="row items-center q-gutter-sm"
            >
              <q-btn
                flat
                color="primary"
                no-caps
                label="Resume in Terminal"
                :loading="starting"
                :disable="!!launchBlocked || !connected"
                @click="resumeHermesTerminal"
              />
              <span v-if="!job.CanContinue"
                >Review any pending prompts in Hermes. Your message won’t be
                sent again.</span
              >
            </div>
            <p
              v-if="
                (job?.CanContinue || job?.CanResumeTerminal) && launchBlocked
              "
              role="status"
            >
              {{ launchBlocked }}
            </p>
            <div v-if="chat && pickingConversation" class="picker-notice">
              <ProviderAvatar tool="Codex" :size="36" />
              <strong>Choose a Codex conversation</strong>
              <span
                >In Terminal, press Enter to resume a selection or Esc to start
                a new chat.</span
              >
              <q-btn
                no-caps
                unelevated
                color="primary"
                label="Switch to Terminal"
                @click="switchView('Terminal')"
              />
            </div>
            <SessionChat
              :nodes="nodes"
              :online="online(node)"
              :node="node"
              :api="api"
              :state="conversation"
              :projects="delegations?.projects"
              :project-files="projectFiles"
              :job="job"
              :next-model="conversation.nextModel"
              :choices="harnessOptions(node, job.Tool, job.Profile)"
              v-else-if="chat && conversation"
              :key="JSON.stringify([name, id])"
              :tool="job.Tool"
              :client="name"
              :profile="job.Profile"
              :one-shot="!!job.OneShot"
              :hermes-stream="!!job.HermesStream"
              :active="inSessions"
              :thread="thread"
              :history-state="job.ChatError ? 'error' : historyState"
              @reload-history="loadHistory"
              :can-continue="!!job.CanContinue"
              :retry-label="
                canRetry ? [name, job.Tool, job.Profile].join(' · ') : ''
              "
              @retry="retryPrompt"
              :finished="job.Status !== 'running'"
              :output="rendered"
              :turns="conversation.turns"
              :disabled="
                !online(node) ||
                starting ||
                (job.OneShot
                  ? !!launchBlocked || !job.CanContinue
                  : job.Status !== 'running') ||
                conversation.pending
              "
              :image-enabled="
                !!job.OneShot?.Native ||
                (job.Tool === 'Claude Code' &&
                  !!node?.Host?.Options?.['Claude Code']?.ImageStream)
              "
              v-model:picture="conversation.picture"
              v-model="conversation.draft"
              @source-session="id = $event"
              :prompts="prompts"
              @visit="visitChat"
              @sent="rememberPrompt"
              @branched="openBranch"
              @send="submitChat"
              @restart="preparePrompt"
              @delegate="delegations.reviewFromChat($event)"
            />
            <div v-if="!job && focused" class="session-empty">
              <p>This conversation is not currently reported by {{ name }}.</p>
              <a href="#sessions">Return to Sessions</a>
            </div>
            <div v-else-if="!job" class="session-empty">
              <h2>
                {{
                  node?.LoadedCodex?.Threads?.length
                    ? 'Open a conversation'
                    : 'Start a session'
                }}
              </h2>
              <p v-if="node?.LoadedCodex?.Threads?.length">
                Browse the loaded Codex conversations above or start a new
                session with a different harness.
              </p>
              <p v-else>
                {{
                  node
                    ? 'Choose New session to configure a harness and profile.'
                    : 'Launch the Synaxis client on a machine to see its available tools.'
                }}
              </p>
              <q-btn
                v-if="node"
                outline
                no-caps
                color="primary"
                label="Choose harness"
                @click="newSession"
              />
            </div>
          </div>
          <component
            v-if="!focused && runtime && split && job && inSessions"
            :is="runtime.SessionMonitor"
            :nodes="nodes"
            :connected="connected"
            :client="name"
            :session="job.ID"
          />
        </section>
        <section class="details" v-if="job && !focused">
          <h2>Session details</h2>
          <div
            class="pair"
            v-for="[label, value] in [
              ['Client', name],
              ['Profile', job.Profile],
              ['Harness', job.Tool],
            ]"
            :key="label"
          >
            <span>{{ label }}</span><b>{{ value }}</b>
          </div>
          <SessionUsage :job="job" :online="online(node)" />
          <details class="identifiers">
            <summary>Session information</summary>
            <code>{{ job.ID }}</code>
            <p v-if="job.WorkDir">{{ job.WorkDir }}</p>
            <ProfileLogin
              v-if="
                accessRole === 'owner' &&
                node.CanProfileLogin &&
                ['Codex', 'Claude Code', 'Hermes'].includes(job.Tool)
              "
              :key="JSON.stringify([name, job.Tool, job.Profile])"
              :api="api"
              :client="name"
              :tool="job.Tool"
              :profile="job.Profile"
              :linked="node.Machine?.Links?.[job.Tool]?.[job.Profile]"
              :disabled="!online(node) || node.Check?.State === 'checking'"
            />
          </details>
          <details
            v-if="node?.GitMode && job.WorkDir"
            :key="JSON.stringify([name, job.ID])"
          >
            <summary>Review workspace changes</summary>
            <p>
              Current checkout at {{ job.WorkDir }}. Changes from other sessions
              using this directory are included.
            </p>
            <WorkspaceGit
              :node="node"
              :path="job.WorkDir"
              :online="online(node)"
              :api="api"
              inspect-only
            />
          </details>
          <p v-if="job.LastPermission">
            Last permission · {{ job.LastPermission.Tool }} ·
            {{ job.LastPermission.Decision }}
          </p>
          <p v-if="node.RecoveryError" role="alert" class="text-negative">
            Client could not save conversation recovery data.
          </p>
          <p v-else-if="node.Recovery && job.CanContinue">
            Encrypted recovery enabled on this client.
          </p>
          <p v-if="job.OneShot">
            {{
              job.Tool === 'Hermes' && !job.HermesStream
                ? 'One-shot'
                : 'Structured'
            }}
            ·
            {{ job.OneShot.Model || 'Default model' }}
            {{ job.OneShot.Effort }}
          </p>
          <details
            v-if="
              node?.LocalTerminal &&
              job.Status === 'running' &&
              !job.OneShot &&
              job.Tool !== 'Shell'
            "
          >
            <summary>Open in local terminal</summary>
            <code v-if="node.CanChooseLocalProfile"
              >synaxis attach {{ job.ID }}</code
            >
            <code v-else
              >synaxis attach -client {{ name }} -server {{ origin }}
              {{ job.ID }}</code
            >
            <p>Run on {{ name }}. Ctrl+] detaches.</p>
          </details>

          <div v-if="job?.Limits?.Mode" class="text-caption">
            {{ describeLimits(job.Limits) }}
          </div>

          <p v-if="job.Stopping" role="status">
            Stopping… The client will force stop after 10 seconds.
          </p>
          <p v-else-if="job.Deadline">
            Scheduled stop · {{ new Date(job.Deadline).toLocaleString() }}
          </p>

          <div class="session-actions">
            <p class="text-negative" v-if="job.ControlError">
              {{ job.ControlError }}
            </p>
            <LimitEditor
              v-if="
                node.CanAdjust &&
                job.Status === 'running' &&
                (node.LimitMode === 'watchdog' || job.Grouped)
              "
              :key="name + '/' + id"
              :mode="node.LimitMode"
              :limits="job.Limits"
              :online="online(node)"
              @adjust="adjust"
            />
            <Activity
              v-if="job?.Status === 'running'"
              :key="name + '/' + id"
              :online="online(node)"
              :state="node.Activity?.[id]"
              :update="(command) => api({ ...command, Node: name, ID: id })"
            />
            <q-toggle
              v-if="node.Pushover && job.Status === 'running'"
              :model-value="alertState === 'watching'"
              label="Notify on exit"
              :disable="!online(node)"
              @update:model-value="send('watch')"
            />
            <span v-else-if="alertState">Exit alert · {{ alertState }}</span>
            <q-btn
              v-if="job.Status === 'running'"
              flat
              no-caps
              class="supervise-action"
              label="Supervise"
              :disable="!online(node)"
              @click="supervise()"
            />
            <q-btn
              v-if="
                job.Status === 'running' && node.CanTimeRuns && !job.Stopping
              "
              flat
              no-caps
              label="Stop gracefully"
              :disable="!online(node)"
              @click="send('graceful-stop')"
            />
            <q-btn
              outline
              no-caps
              color="negative"
              label="Force stop"
              :disable="!online(node)"
              v-if="job.Status === 'running'"
              @click="send('stop')"
            />
          </div>
        </section>
      </div>
      <Delegations
        v-show="
          [
            'Delegations',
            'Inbox',
            'Supervision',
            'Factory',
            'Approvals',
            'Projects',
          ].includes(page)
        "
        :page="page"
        :api="api"
        @navigate="navigate"
        ref="delegations"
        :rows="rows"
        :history-error="historyError"
        :history-ready="historyReady"
        :role="accessRole"
        :operator-key="key"
        :connected="connected"
        :nodes="nodes"
        @profile-issue="checkAffectedProfile"
        @inspect="inspectTask"
        @open-session="showConversation"
        @launch-role="prepareRole"
      />
      <Analytics
        :first-action="
          Object.keys(nodes).length
            ? 'New session'
            : accessRole === 'owner'
              ? 'Pair a client'
              : ''
        "
        @start="navigate(Object.keys(nodes).length ? 'New session' : 'Pair')"
        v-if="
          page === 'Analytics' && (historyReady || historyError || rows.length)
        "
        :rows="rows"
        :tasks="delegations?.tasks || []"
        :projects="delegations?.projects || []"
        :error="historyError"
      />
      <SessionHistory
        :owner="accessRole === 'owner'"
        :first-action="
          Object.keys(nodes).length
            ? 'New session'
            : accessRole === 'owner'
              ? 'Pair a client'
              : ''
        "
        @start="navigate(Object.keys(nodes).length ? 'New session' : 'Pair')"
        :api="api"
        @refresh="historyVersion++"
        v-if="
          page === 'History' && (historyReady || historyError || rows.length)
        "
        :rows="rows"
        :connected="connected"
        :nodes="nodes"
        :error="historyError"
        :describe-limits="describeLimits"
        @open="openClient"
      />
    </main>
  </div>
</template>
<style>
.session-panel {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(290px, 26vw, 370px);
  gap: 18px;
  align-items: start;
}
.session-head,
.quiet-links {
  grid-column: 1/-1;
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}
.session-head h1 {
  margin: 0 auto 0 0;
}
.session-head .q-select {
  width: 230px;
}
.session-work {
  padding: 0;
  overflow: hidden;
}
.picker-notice {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  text-align: center;
  min-height: 300px;
}
.picker-notice span {
  max-width: 36ch;
  color: var(--muted);
}
.session-work.split {
  display: grid;
  grid-column: 1/-1;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.session-work.split .session-toolbar,
.session-work.split .session-tabs {
  grid-column: 1/-1;
}
.session-work.split + .details {
  grid-column: 1/-1;
}
@media (max-width: 960px) {
  .session-work.split {
    grid-template-columns: minmax(0, 1fr);
  }
}
.session-work:only-of-type {
  grid-column: 1/-1;
}
.session-body {
  padding: 18px;
  overflow-wrap: anywhere;
}
.session-tabs {
  position: relative;
  display: flex;
  overflow: auto;
  scrollbar-width: thin;
}
.session-tabs button {
  white-space: nowrap;
  background: transparent;
  border: none;
  border-right: 1px solid var(--hd-c-divider);
  color: inherit;
  cursor: pointer;
  font: inherit;
  font-size: 13px;
  padding: 16px;
  flex: none;
}
.session-tabs:not(:empty) {
  border-bottom: 1px solid var(--hd-c-divider);
}
.session-tabs button[aria-pressed='true'] {
  box-shadow: inset 0 -3px #1685d8;
  color: var(--hd-c-link);
  background: var(--hd-c-pressed);
}
.session-tabs button:focus-visible {
  outline-offset: -3px;
}
.details {
  overflow-wrap: anywhere;
}
.details h2 {
  font-size: 18px;
  line-height: 1.5;
  margin: 0 0 16px;
  font-weight: 600;
  letter-spacing: normal;
}
.details .pair {
  display: flex;
  gap: 18px;
  justify-content: space-between;
  font-size: 13px;
  margin-bottom: 10px;
}
.details .pair b {
  text-align: right;
}
.details .usage,
.session-actions {
  border-top: 1px solid var(--hd-c-divider);
  margin-top: 16px;
  padding-top: 14px;
}
.session-actions {
  display: grid;
  gap: 8px;
  grid-template-columns: minmax(0, 1fr);
}
.session-actions .q-field {
  width: 100%;
}
@media (max-width: 1100px) {
  .session-panel {
    grid-template-columns: minmax(0, 1fr);
  }
  .details .usage {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .details .usage .text-caption {
    grid-column: 1/-1;
  }
}
@media (max-width: 600px) {
  .session-head .q-select {
    order: 3;
    width: 100%;
  }
  .session-body {
    padding: 12px;
  }
  .session-body .console {
    padding: 8px;
  }
}

.launch {
  grid-column: 1/-1;
  width: min(100%, 960px);
  margin-inline: auto;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 12px;
  container-type: inline-size;
}
.launch h1,
.launch p {
  margin: 0;
}
.launch > section {
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow-wrap: anywhere;
}
.launch .pick {
  display: grid;
  grid-template-columns: 135px minmax(0, 1fr);
  align-items: center;
  gap: 8px;
}
.launch .pick > div,
.launch .quick-paths {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  min-width: 0;
}
.launch .pick button,
.launch .quick-paths button {
  border: 1px solid var(--line);
  display: flex;
  align-items: center;
  gap: 8px;
  font: inherit;
  font-size: 14px;
  line-height: 1.3;
  background: none;
  border-radius: 10px;
  color: inherit;
  padding: 8px 11px;
  cursor: pointer;
  text-align: left;
  max-width: 100%;
  overflow-wrap: anywhere;
}
.launch .pick button[aria-pressed='true'],
.launch .quick-paths button[aria-pressed='true'] {
  border-color: var(--hd-c-link);
  background: color-mix(in srgb, var(--hd-c-link) 10%, transparent);
}
.launch .pick button:hover,
.launch .quick-paths button:hover {
  background: var(--tint);
}
.launch .pick small {
  display: block;
  text-transform: none;
  font-size: 12px;
  color: var(--muted);
  letter-spacing: normal;
}
.launch details > summary:before {
  content: '+';
  margin-right: 8px;
  color: var(--hd-c-link);
}
.launch details[open] > summary:before {
  content: '−';
}
.launch .model-options[open] > * {
  margin-bottom: 8px;
}
.launch summary {
  cursor: pointer;
  padding: 6px 0;
  font-weight: 600;
}
.launch summary span {
  font-size: 13px;
  color: var(--muted);
}
.launch .limit-fields {
  display: grid;
  gap: 10px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.limit-fields > :not(.q-field) {
  grid-column: 1/-1;
}
.launch-footer {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--line);
  padding-top: 12px;
}
.launch .review {
  font-size: 13px;
  color: var(--muted);
  min-width: 0;
}
.launch .review strong {
  font-size: 15px;
  color: var(--hd-c-text);
}
.launch .q-btn {
  max-width: 100%;
}
.launch-footer > .q-btn {
  flex: none;
}
@container (max-width:680px) {
  .launch .pick[aria-label='Client'] > div {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(130px, 100%), 1fr));
  }
  .launch .pick[aria-label='Client'] button {
    min-width: 0;
    white-space: normal;
    text-align: left;
  }
  .launch .pick[aria-label='Client'] button > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .launch .pick button:disabled {
    opacity: 0.62;
    cursor: default;
  }
  .launch .pick,
  .launch .limit-fields {
    grid-template-columns: minmax(0, 1fr);
  }
  .launch-footer {
    align-items: stretch;
    flex-direction: column;
  }
  .launch > section {
    padding: 12px;
    gap: 10px;
  }
  .launch .pick button {
    padding: 6px 8px;
    gap: 5px;
    font-size: 13px;
  }
  .launch .pick > div {
    gap: 5px;
  }
  .launch .pick {
    gap: 5px;
  }
}

.workspace {
  min-height: 100dvh;
  display: flow-root;
  background: var(--canvas);
  --rail: 214px;
  margin-left: var(--rail);
}
.crumb span {
  margin: 0 10px;
}
@media (max-width: 960px) {
  .workspace {
    margin-left: 0;
    padding-bottom: calc(86px + env(safe-area-inset-bottom));
  }
  html {
    scroll-padding-bottom: calc(86px + env(safe-area-inset-bottom));
  }
  .workspace header {
    padding: 10px 4%;
    font-size: 13px;
    flex-wrap: wrap;
  }
  .crumb span {
    margin: 0 3px;
  }
}
body {
  background: var(--hd-c-bg);
  color: var(--hd-c-fg);
  font: var(--hd-font-size-default) var(--hd-font-family-base);
}
header {
  display: flex;
  gap: 24px;
  align-items: center;
  background: var(--hd-c-surface);
  padding: 16px 5%;
  border-bottom: 1px solid var(--hd-c-divider);
}
header b {
  font-size: 22px;
  margin-right: 6px;
}
header span,
small {
  color: var(--hd-c-link);
}
header > button:first-of-type {
  margin-left: auto;
}
section {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  padding: 16px;
  border-radius: 14px;
}
.access-panel {
  margin: 14vh auto;
  width: min(420px, 94%);
}
main {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  margin: 32px auto;
  width: 94%;
  max-width: 1350px;
}
small {
  font-weight: 700;
  letter-spacing: 1.5px;
  font-size: 11px;
}

i {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--hd-c-fg-disabled);
  margin-right: 8px;
}
.up {
  background: var(--q-positive);
}
h1 {
  font: 600 23px var(--hd-font-family-base);
  margin: 12px 0 20px;
}
.touch-keys {
  display: none;
}
@media (max-width: 960px), (pointer: coarse) {
  .touch-keys {
    display: flex;
    gap: 4px;
    overflow: auto;
    margin-top: 8px;
  }
  .touch-keys .q-btn {
    flex: 1 0 auto;
    min-width: 44px;
    min-height: 44px;
    background: var(--hd-c-pressed);
  }
}
.console {
  background: #101923;
  padding: 14px;
  border-radius: 9px;
  overflow: auto;
  margin-top: 16px;
}
.xterm {
  width: max-content;
  min-width: 100%;
}
@media (max-width: 1080px) {
  main {
    grid-template-columns: minmax(0, 1fr);
  }
  header nav {
    order: 3;
    width: 100%;
  }
  header {
    flex-wrap: wrap;
    gap: 8px;
  }
}
</style>

<style src="./workspace.css"></style>
