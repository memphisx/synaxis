<script setup>
import { HdSquircle } from '@etesian-design/vue'
import ProviderAvatar from './ProviderAvatar.vue'
import DocumentPreview from './DocumentPreview.vue'
function fileText(data) {
  return new TextDecoder().decode(
    Uint8Array.from(atob(data), (c) => c.charCodeAt(0)),
  )
}
import DraftStorage from './DraftStorage.vue'
const ConversationDesk = defineAsyncComponent(
  () => import('./ConversationDesk.vue'),
)
import TranscriptDialog from './TranscriptDialog.vue'
import ChangePreview from './ChangePreview.vue'
import Dictation from './Dictation.vue'
import AttachmentTray from './AttachmentTray.vue'
import PromptImage from './PromptImage.vue'
import PromptFile from './PromptFile.vue'
import { computed, ref, watch, defineAsyncComponent } from 'vue'
import { exportFile, Notify } from 'quasar'
import { copyText } from './copy.js'
import {
  codexScreen,
  chatMessages,
  filterChat,
  chatExport,
  forkDraft,
} from './chat.js'
import { nativeDownload, reviewItems } from './review.js'
import { chatCommands } from './chatCommands.js'
import { runEvents } from './runEvents.js'
const ReviewPanel = defineAsyncComponent(() => import('./ReviewPanel.vue'))
const MessageText = defineAsyncComponent(() => import('./MessageText.vue'))
const props = defineProps({
  online: Boolean,
  nodes: Object,
  prompts: Object,
  node: Object,
  state: Object,
  api: Function,
  projects: Array,
  projectFiles: Function,
  job: Object,
  choices: Object,
  nextModel: String,
  client: String,
  profile: String,
  active: Boolean,
  oneShot: Boolean,
  imageEnabled: Boolean,
  hermesStream: Boolean,
  thread: Array,
  historyState: String,
  readOnly: Boolean,
  canContinue: Boolean,
  retryLabel: String,
  finished: Boolean,
  tool: String,
  output: String,
  turns: Array,
  disabled: Boolean,
})
const draft = defineModel()
const draftBytes = computed(() => new TextEncoder().encode(draft.value).length)
const info = computed(() => props.job.ChatState)
const commands = computed(() => (props.oneShot ? chatCommands(props.job) : []))
const modelMenu = computed(
  () =>
    props.tool !== 'Hermes' &&
    commands.value.includes('model') &&
    /^\/model(?: |$)/.test(draft.value),
)
const suggestions = computed(() => {
  if (!commands.value.length) return []
  if (modelMenu.value)
    return [
      ...new Set(['default', ...props.choices.models, ...props.choices.recent]),
    ]
      .filter((n) => n.startsWith(draft.value.slice(7)))
      .map((n) => '/model ' + n)
  if (!/^\/[\w.:-]*$/.test(draft.value)) return []
  return commands.value
    .map((n) => '/' + n)
    .filter((n) => n.startsWith(draft.value))
})
function choose(value) {
  draft.value =
    value + (value === '/' || value.startsWith('/model ') ? '' : ' ')
  if (value.startsWith('/model ') && !props.disabled && !picture.value)
    emit('send')
  editor.value?.focus()
}
const picture = defineModel('picture')
const reading = ref(false)
const tray = ref()
function acceptFiles(event) {
  if (!tray.value) return
  const files = (event.dataTransfer || event.clipboardData)?.files
  if (files?.length) {
    event.preventDefault()
    tray.value.add(files)
  }
}
function enqueuePrompt() {
  if (
    !draft.value.trim() ||
    draft.value.trimStart().startsWith('/') ||
    props.state.outbox.length >= 8 ||
    new TextEncoder().encode(draft.value).length > 4096 ||
    /[\x00-\x09\x0b-\x1f\x7f-\x9f]/.test(draft.value)
  )
    return Notify.create('Queue up to eight plain prompts of 4096 bytes each.')
  props.state.outbox.push(draft.value)
  draft.value = ''
}

const emit = defineEmits([
  'reload-history',
  'send',
  'restart',
  'retry',
  'delegate',
  'branched',
  'visit',
  'sent',
  'source-session',
])
const confirmRetry = ref(false)
function retry() {
  confirmRetry.value = false
  emit('retry')
}
watch(
  () => props.active,
  () => (confirmRetry.value = false),
)
const feed = ref()
const following = ref(true)
function latest() {
  following.value = true
  if (feed.value) feed.value.scrollTop = feed.value.scrollHeight
}

const decoded = new Map()
const messages = computed(() => {
  if (props.oneShot && (props.tool !== 'Hermes' || props.hermesStream))
    return props.thread.flatMap((turn, index) => {
      const messages = []
      if (turn.recovered)
        messages.push({
          label: turn.interrupted
            ? 'Turn interrupted'
            : 'Conversation recovered',
          text: turn.interrupted
            ? 'Review the workspace before continuing. The previous request may have made changes. Nothing was resent.'
            : turn.raw
              ? 'Retained output restored. Send a follow-up to continue.'
              : 'Send a follow-up to resume with the provider. Earlier output was not recorded.',
        })
      if (!index && turn.parent)
        messages.push({
          label: 'Earlier turns',
          text: 'Earlier output is no longer retained on this client.',
        })
      if (turn.prompt)
        messages.push({ mine: true, text: turn.prompt, files: turn.files })
      if (turn.truncated)
        messages.push({
          label: 'Partial history',
          text: 'The start of this turn is outside the retained output window.',
        })
      let data = decoded.get(turn.id)
      if (!data || !turn.finished || data.raw !== turn.raw) {
        data = {
          raw: turn.raw,
          rows: runEvents(turn.raw, props.tool, turn.finished),
        }
        if (turn.finished) decoded.set(turn.id, data)
      }
      messages.push(...data.rows)
      return messages.map((m) => ({ ...m, turn: index + 1 }))
    })
  const rows = chatMessages(props.turns, props.output)
  return props.tool === 'Codex'
    ? rows.flatMap((m) => (m.mine ? m : codexScreen(m.text)))
    : rows
})
const panel = ref(''),
  selection = ref(),
  width = ref(46)
const items = computed(() => ({
  ...reviewItems(messages.value, props.tool),
  usage: messages.value.filter((m) => m.label === 'Reported usage'),
}))
function show(tab, item) {
  panel.value = tab
  selection.value = item
}
function insert(text) {
  const base = draft.value.replace(/(?:^|\s)@[\w.:-]*$/, '')
  const result = [base, text].filter(Boolean).join('\n\n')
  if (new TextEncoder().encode(result).length > 4096)
    return Notify.create(
      'This selection exceeds the prompt limit. Attach the file or select fewer lines.',
    )
  draft.value = result.replace(/\r\n?/g, '\n').replace(/\t/g, '    ')
  panel.value = ''
  editor.value?.focus()
}
function attach(item) {
  if (!tray.value)
    return Notify.create('Wait for this turn to finish before attaching files.')
  draft.value = draft.value.replace(/(?:^|\s)@[\w.:-]*$/, '')
  tray.value.add([
    new File(
      [item.text],
      item.path.split('/').at(-1) + (item.patch ? '.patch' : ''),
    ),
  ])
  panel.value = ''
}
function handoff(item) {
  const text =
    'Review this ' +
    item.path +
    ' from ' +
    props.tool +
    ' on ' +
    props.client +
    '. Report issues and suggest changes.\n\n' +
    item.text
  if (new TextEncoder().encode(text).length > 4096)
    return Notify.create(
      'Select a shorter excerpt for handoff (4096 bytes maximum).',
    )
  emit('delegate', text)
}
const answers = computed(() =>
  messages.value.filter((m) => m.label === props.tool && !m.detail && !m.mine),
)
const references = computed(() => {
  if (!mention.value) return []
  const query = draft.value.split('@').at(-1).toLowerCase()
  return [
    ...(props.node.CanInspectFiles && props.job.WorkDir
      ? [
          { name: 'file', tab: 'Files' },
          { name: 'folder', text: props.job.WorkDir },
        ]
      : []),
    { name: 'git:changes', tab: 'Changes' },
    { name: 'tools', tab: 'Activity' },
    {
      name: 'client',
      text: [props.client, props.tool, props.profile, props.job.WorkDir]
        .filter(Boolean)
        .join(' · '),
    },
    { name: 'session', tab: 'Compare' },
    { name: 'saved', tab: 'Saved' },
    ...(props.projects || []).map((p) => ({
      name: 'project:' + p.Name,
      text: [p.Name, p.Goal, p.Instructions].filter(Boolean).join('\n'),
    })),
    ...answers.value
      .slice(-5)
      .reverse()
      .map((m) => ({ name: 'turn:' + m.turn, text: m.text })),
  ]
    .filter((r) => r.name.toLowerCase().includes(query))
    .slice(0, 12)
})
const mention = computed(
  () => props.oneShot && /(?:^|\s)@[\w.:-]*$/.test(draft.value),
)
const fork = ref('')
const editingFork = ref(false)
const forkPoint = ref('')
const forkRequest = ref('')
const forkError = ref('')
const branching = ref(false)
const branchAvailable = computed(
  () =>
    props.node.CanBranch &&
    props.canContinue &&
    forkPoint.value &&
    ((props.tool === 'Claude Code' &&
      props.node.Host?.Options?.[props.tool]?.ForkSession) ||
      (props.tool === 'Hermes' &&
        props.job.OneShot?.ACP &&
        info.value?.CanFork) ||
      props.tool === 'Synaxis'),
)
async function sendBranch() {
  if (!branchAvailable.value || props.disabled || branching.value) return
  const text = forkRequest.value.trim()
  if (
    !text ||
    text.startsWith('/') ||
    new TextEncoder().encode(text).length > 4096 ||
    /[\x00-\x09\x0b-\x1f\x7f-\x9f]/.test(text)
  ) {
    forkError.value = 'Enter a plain prompt up to 4096 bytes.'
    return
  }
  const client = props.client,
    parent = props.job.ID
  branching.value = true
  forkError.value = ''
  try {
    const next = await props.api({
      Action: 'branch',
      Node: client,
      Parent: parent,
      ForkAt: forkPoint.value,
      Input: text,
    })
    editingFork.value = false
    emit('branched', client, parent, next, text)
  } catch (e) {
    forkError.value = e.message
  } finally {
    branching.value = false
  }
}
watch(
  () => props.job.ID,
  () => {
    editingFork.value = false
  },
)
function forkNative() {
  if (
    !forkPoint.value ||
    draft.value ||
    props.disabled ||
    props.state.attachments.length ||
    picture.value ||
    props.state.outbox.length
  )
    return
  draft.value = '/fork ' + forkPoint.value
  editingFork.value = false
  emit('send')
}
const forkBytes = computed(() => new TextEncoder().encode(fork.value).length)
function selectReply(message) {
  forkRequest.value = ''
  forkError.value = ''
  forkPoint.value = ['Synaxis', 'Hermes'].includes(props.tool)
    ? message.turn === props.thread.length &&
      messages.value.findLast((m) => m.label === props.tool) === message
      ? 'latest'
      : ''
    : message.forkPoint
  fork.value = forkDraft(messages.value, message, props.tool)
  editingFork.value = true
}
const query = ref('')
const editor = ref()
const windowSize = ref(80)
const visible = computed(() => filterChat(messages.value, query.value))
function resize(event) {
  const target = event.currentTarget
  if (!target.hasPointerCapture(event.pointerId)) return
  const rect = target.parentElement.getBoundingClientRect()
  width.value = Math.max(
    32,
    Math.min(67, Math.round(((rect.right - event.clientX) * 100) / rect.width)),
  )
}
function download() {
  if (nativeDownload('synaxis-chat.txt', chatExport(visible.value, props.tool)))
    return
  if (
    exportFile(
      'synaxis-chat.txt',
      chatExport(visible.value, props.tool),
      'text/plain;charset=utf-8',
    ) !== true
  )
    Notify.create('Download unavailable.')
}
function reuse(text) {
  if (draft.value.trim())
    return Notify.create('Clear your draft before reusing a prompt.')
  query.value = ''
  draft.value = text
  editor.value?.focus()
}
watch(
  query,
  () => {
    if (feed.value)
      feed.value.scrollTop = query.value ? 0 : feed.value.scrollHeight
  },
  { flush: 'post' },
)
function track() {
  const el = feed.value
  following.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40
}
watch(
  [messages, feed],
  () => {
    if (feed.value && following.value && !query.value)
      feed.value.scrollTop = feed.value.scrollHeight
  },
  { flush: 'post' },
)
watch(
  [draft, editor],
  () => {
    const field = editor.value
    if (!field) return
    field.style.height = 'auto'
    field.style.height = field.scrollHeight + 'px'
  },
  { flush: 'post' },
)
function enter(event) {
  if (event.isComposing || window.matchMedia('(pointer: coarse)').matches)
    return
  event.preventDefault()
  if (!props.disabled && !reading.value && !event.repeat) emit('send')
}
</script>

<template>
  <div
    class="chat-layout"
    :class="{ expanded: !!panel }"
    :style="{ '--inspector': width + '%' }"
  >
    <div
      class="conversation"
      @dragover.prevent
      @drop.prevent="acceptFiles"
      @paste="acceptFiles"
    >
      <div class="chat-header">
        <ConversationDesk
          v-if="oneShot && !readOnly"
          :nodes="nodes"
          :job="job"
          :prompts="prompts"
          :messages="messages"
          :client="client"
          :api="api"
          :state="state"
          @visit="(...a) => emit('visit', ...a)"
          @sent="(...a) => emit('sent', ...a)"
        />
        <button
          v-if="
            job.BranchedFrom &&
            node.Sessions?.some((s) => s.ID === job.BranchedFrom)
          "
          class="chat-choice"
          @click="emit('source-session', job.BranchedFrom)"
        >
          ← Original · {{ job.BranchedFrom.slice(-4) }}
        </button>
        <button
          class="chat-choice"
          v-if="oneShot"
          @click="
            panel
              ? show('')
              : show(
                  items.changes.length
                    ? 'Changes'
                    : node.CanInspectFiles && job.WorkDir
                      ? 'Files'
                      : 'Activity',
                )
          "
          :aria-expanded="!!panel"
        >
          Workspace{{
            items.changes.length ? ' · ' + items.changes.length : ''
          }}
        </button>
        <button
          class="chat-choice"
          v-if="oneShot && items.artifacts.length"
          @click="show('Artifacts')"
        >
          {{ items.artifacts.length }}
          {{ items.artifacts.length === 1 ? 'artifact' : 'artifacts' }}
        </button>
        <button
          class="chat-choice"
          v-if="oneShot && items.plan.length"
          @click="show('Activity')"
        >
          Plan
          {{ items.plan.filter((x) => x.status === 'completed').length }}/{{
            items.plan.length
          }}
        </button>
        <button
          v-if="tool !== 'Hermes' && commands.includes('model')"
          class="chat-choice"
          :disabled="!!draft"
          @click="choose('/model')"
        >
          {{
            nextModel !== undefined
              ? (nextModel || 'Default') + ' · next'
              : info?.Model || job.OneShot.Model || 'Model'
          }}
        </button>
        <q-btn
          v-if="
            oneShot &&
            node.CanChatCommands &&
            ['Claude Code', 'Codex'].includes(tool) &&
            choices.efforts.length > 1
          "
          dense
          flat
          no-caps
          aria-label="Reasoning effort"
          :label="(state.nextEffort ?? job.OneShot.Effort) || 'Effort'"
        >
          <q-menu auto-close
            ><q-list dense
              ><q-item
                v-for="option in choices.efforts"
                :key="option"
                clickable
                @click="state.nextEffort = option === 'Default' ? '' : option"
                >{{ option }}</q-item
              ></q-list
            ></q-menu
          >
        </q-btn>
        <span
          v-if="info?.Used > 0"
          :title="
            info.Estimated
              ? 'Estimated from the latest input and cache tokens'
              : 'Provider-reported context'
          "
          >Context {{ info.Estimated ? '≈' : '' }}{{ info.Used.toLocaleString()
          }}<template v-if="info.Window > 0">
            / {{ info.Window.toLocaleString() }} ·
            {{ Math.round((100 * info.Used) / info.Window) }}%</template
          ></span
        >
        <span v-if="info?.MaxOutput > 0"
          >{{ info.MaxOutput.toLocaleString() }} max output</span
        >
        <span
          v-for="q in job.ChatLimits"
          :key="q.Label"
          :title="'Resets ' + new Date(q.Reset).toLocaleString()"
          >{{ q.Label }} · {{ q.Used }}% used</span
        >
        <details v-if="info?.Jobs?.length" class="chat-jobs">
          <summary>
            {{ info.Jobs.length }}
            {{ finished ? 'last reported' : 'active' }}
            {{ info.Jobs.length === 1 ? 'task' : 'tasks' }}
          </summary>
          <div v-for="task in info.Jobs" :key="task.task_id">
            {{ task.is_backgrounded ? 'Background · ' : ''
            }}{{ task.description || task.task_type || task.task_id }}
            <span v-if="task.usage?.total_tokens"
              >· {{ task.usage.total_tokens.toLocaleString() }} tokens</span
            >
          </div>
        </details>
        <span v-if="oneShot && !finished" class="working" role="status"
          >{{ tool }} is working…</span
        >
        <span v-else-if="oneShot && thread.length > 1"
          >{{ thread.length }} turns</span
        >
        <span v-if="historyState === 'loading'" role="status"
          >Loading conversation…</span
        >
        <span v-if="historyState === 'missing'"
          >Earlier recording unavailable</span
        >
        <span v-if="historyState === 'error'" role="alert"
          >Recording failed on this client</span
        >
        <q-btn
          v-if="historyState === 'retry'"
          dense
          flat
          no-caps
          label="Retry history"
          @click="emit('reload-history')"
        />
        <details class="chat-utilities">
          <summary>
            Search and export{{ query ? ' · Filter active' : '' }}
          </summary>
          <div class="chat-tools">
            <q-input
              v-model="query"
              dense
              outlined
              type="search"
              label="Find in chat"
              maxlength="256"
            />
            <small v-if="query" role="status"
              >{{ visible.length }} / {{ messages.length }}</small
            >
            <q-btn
              dense
              flat
              no-caps
              color="primary"
              :disable="!visible.length"
              :label="query.trim() ? 'Export matches' : 'Export chat'"
              @click="download"
            />
            <DraftStorage
              v-if="oneShot && canContinue && !readOnly"
              :state="state"
              :job="job"
              :client="client"
            />
            <TranscriptDialog
              v-if="visible.length"
              :source="() => chatExport(visible, tool)"
            />
          </div>
        </details>
      </div>
      <div v-if="retryLabel && thread.at(-1)?.prompt" class="q-mt-sm">
        <q-btn
          v-if="!confirmRetry"
          dense
          flat
          no-caps
          label="Retry last prompt"
          @click="confirmRetry = true"
        />
        <div v-else class="retry-box" role="group" aria-label="Confirm retry">
          <b>{{ retryLabel }}</b>
          <p>
            Start a separate session with only the last prompt and the same
            workspace, model and limits. Earlier messages and exit watches stay
            with the original session. This can repeat changes and incur
            charges.
          </p>
          <pre>{{ thread.at(-1).prompt }}</pre>
          <q-btn
            flat
            no-caps
            label="Cancel retry"
            @click="confirmRetry = false"
          />
          <q-btn color="primary" no-caps label="Run again" @click="retry" />
        </div>
      </div>
      <div
        class="feed"
        ref="feed"
        @scroll="track"
        tabindex="0"
        aria-label="Session output"
      >
        <p v-if="!messages.length">
          {{
            readOnly
              ? 'No recorded messages available.'
              : finished
                ? 'No readable events. Check Terminal for raw output.'
                : 'Waiting for session output…'
          }}
        </p>
        <p v-else-if="!visible.length">No messages match your search.</p>
        <button
          v-if="visible.length > windowSize"
          class="chat-choice"
          @click="windowSize += 80"
        >
          Load earlier messages · {{ visible.length - windowSize }}
        </button>
        <article
          v-for="(message, i) in visible.slice(-windowSize)"
          :key="i"
          :class="{ mine: message.mine }"
        >
          <div
            v-if="tool === 'Synaxis' && message.label === 'Provider summary'"
            class="usage"
            role="status"
          >
            {{ message.text }}
          </div>
          <div v-else-if="message.label === 'Reported usage'" class="usage">
            {{ message.text }}
          </div>
          <details v-else-if="message.detail" :open="!!query.trim()">
            <summary>{{ message.label }}</summary>
            <ChangePreview v-if="message.patch" :text="message.text" />
            <pre v-else>{{ message.text }}</pre>
            <q-btn
              dense
              flat
              no-caps
              label="Copy output"
              @click="copyText(message.text)"
            />
          </details>
          <template v-else>
            <div class="author" v-if="!message.mine">
              <ProviderAvatar :tool="tool" :size="34" />{{
                message.label || tool
              }}
              <small>{{ client }} · {{ profile }}</small>
            </div>
            <MessageText v-if="message.label === tool" :text="message.text" />
            <div v-else>{{ message.text }}</div>
            <details v-for="(file, index) in message.files" :key="index">
              <summary>{{ file.Name }}</summary>
              <img
                v-if="file.Kind === 'image'"
                :src="file.Data"
                :alt="file.Name"
                loading="lazy"
                style="max-width: 100%; max-height: 300px"
              />
              <pre v-else-if="file.Kind === 'text'">{{
                fileText(file.Data)
              }}</pre>
              <template v-else
                ><DocumentPreview
                  :data="file.Data"
                  mime="application/pdf"
                  :name="file.Name"
                />
                <a
                  :download="file.Name"
                  :href="'data:application/pdf;base64,' + file.Data"
                  >Download PDF</a
                ></template
              >
            </details>
            <div class="message-actions">
              <q-btn
                v-if="oneShot"
                dense
                flat
                no-caps
                size="sm"
                label="Quote"
                @click="insert('> ' + message.text.replaceAll('\n', '\n> '))"
              />
              <q-btn
                v-if="oneShot"
                dense
                flat
                no-caps
                size="sm"
                :label="
                  state.pins.includes(message.text)
                    ? 'Pinned message'
                    : 'Pin message'
                "
                @click="
                  state.pins.includes(message.text)
                    ? show('Saved')
                    : (state.pins = [...state.pins.slice(-19), message.text])
                "
              />
              <q-btn
                v-if="oneShot && !readOnly && message.label === tool"
                dense
                flat
                no-caps
                size="sm"
                label="Ask another agent"
                @click="handoff({ text: message.text, path: 'reply' })"
              />
              <q-btn
                dense
                flat
                no-caps
                size="sm"
                label="Copy"
                @click="copyText(message.text)"
              />
              <q-btn
                v-if="message.mine && (!oneShot || canContinue)"
                dense
                flat
                no-caps
                size="sm"
                label="Reuse prompt"
                :disable="disabled"
                @click="reuse(message.text)"
              />
              <q-btn
                v-if="!readOnly && message.mine && oneShot && finished"
                dense
                flat
                no-caps
                size="sm"
                label="Edit as new"
                @click="emit('restart', message.text)"
              />
              <q-btn
                v-if="
                  !readOnly &&
                  oneShot &&
                  finished &&
                  message.label === tool &&
                  !query.trim()
                "
                dense
                flat
                no-caps
                size="sm"
                label="Fork here"
                @click="selectReply(message)"
              />
            </div>
          </template>
        </article>
      </div>
      <button v-if="!following && !query" class="latest" @click="latest">
        ↓ Latest
      </button>
      <q-dialog v-model="editingFork" @hide="fork = ''">
        <q-card style="width: 620px; max-width: 96vw">
          <q-card-section>
            <h3>Fork conversation</h3>
            <template v-if="branchAvailable">
              <p>
                {{
                  tool === 'Claude Code'
                    ? 'Start a new Claude session through this reply. Later turns are excluded.'
                    : tool === 'Hermes'
                      ? 'Branch from the latest Hermes session state.'
                      : 'Copy the recent conversation retained by this client.'
                }}
                The original chat stays available. Both sessions use the same
                working directory.
              </p>
              <q-input
                outlined
                autogrow
                label="First message on the branch"
                v-model="forkRequest"
                :disable="branching"
              />
              <p v-if="forkError" role="alert">{{ forkError }}</p>
              <q-btn
                no-caps
                color="primary"
                :disable="disabled || !forkRequest.trim()"
                :loading="branching"
                label="Send on new branch"
                @click="sendBranch"
              />
              <h4>Or start from edited text</h4>
            </template>
            <template
              v-if="
                forkPoint &&
                tool === 'Codex' &&
                node.CanForkTurn &&
                job.OneShot?.Native &&
                canContinue
              "
            >
              <p>
                Continue from this completed turn in a separate Codex thread.
                The original thread and workspace files stay unchanged.
              </p>
              <q-btn
                no-caps
                color="primary"
                label="Fork in Codex"
                :disable="
                  !!draft ||
                  disabled ||
                  !!state.attachments.length ||
                  !!picture ||
                  !!state.outbox.length
                "
                @click="forkNative"
              />
              <small
                v-if="
                  draft ||
                  state.attachments.length ||
                  picture ||
                  state.outbox.length
                "
                >Clear the draft, attachments and queue first.</small
              >
              <h4>Or start from edited text</h4>
            </template>
            <p>
              Review retained prompts and replies through this answer. Remove
              sensitive text and add your next request. The new session starts
              with this text only and shares the original working directory.
            </p>
            <q-input
              outlined
              type="textarea"
              label="Fork context"
              v-model="fork"
              :hint="forkBytes + ' / 4096 bytes'"
              :error="forkBytes > 4096"
              error-message="Shorten the draft to 4096 bytes."
            />
          </q-card-section>
          <q-card-actions align="right">
            <q-btn flat no-caps label="Cancel" @click="editingFork = false" />
            <q-btn
              no-caps
              color="primary"
              label="Prepare new session"
              :disable="!fork.trim() || forkBytes > 4096"
              @click="emit('restart', fork)"
            />
          </q-card-actions>
        </q-card>
      </q-dialog>
      <details v-if="state.outbox.length">
        <summary>
          {{ state.outbox.length }} queued ·
          {{ state.paused ? 'paused' : 'sends while this chat is open' }}
        </summary>
        <button type="button" @click="state.paused = !state.paused">
          {{ state.paused ? 'Resume queue' : 'Pause queue' }}
        </button>
        <div
          v-for="(text, i) in state.outbox"
          :key="i"
          class="row items-center no-wrap"
        >
          <span class="ellipsis col">{{ text }}</span>
          <q-btn
            flat
            dense
            no-caps
            label="Edit"
            :disable="!!draft"
            @click="draft = state.outbox.splice(i, 1)[0]"
          /><q-btn
            flat
            dense
            no-caps
            label="Remove"
            @click="state.outbox.splice(i, 1)"
          />
        </div>
      </details>
      <div
        v-if="references.length"
        class="slash-list"
        role="group"
        aria-label="Context references"
      >
        <button
          v-for="(r, i) in references"
          :key="i"
          class="chat-choice"
          @click="r.tab ? show(r.tab) : insert(r.text)"
        >
          @{{ r.name }}
        </button>
      </div>
      <div class="composer-tools">
        <AttachmentTray
          v-if="
            canContinue &&
            node.CanAttach &&
            (imageEnabled ||
              job.OneShot?.ACP ||
              ['Codex', 'Synaxis'].includes(tool))
          "
          :images="imageEnabled"
          ref="tray"
          :tool="tool"
          v-model="state.attachments"
          :projects="projects"
          :project-files="projectFiles"
          :disabled="disabled"
          @reading="reading = $event"
        />
        <PromptImage
          v-else-if="imageEnabled && canContinue"
          v-model="picture"
          :disabled="disabled || reading"
          @reading="reading = $event"
        />
        <PromptFile
          v-if="oneShot && canContinue"
          v-model="draft"
          :disabled="disabled"
        />
        <Dictation
          v-if="active && (!oneShot || canContinue)"
          v-model="draft"
          :disabled="disabled"
        />
      </div>
      <div
        v-if="suggestions.length"
        class="slash-list"
        role="group"
        aria-label="Command suggestions"
      >
        <button
          v-for="item in suggestions"
          :key="item"
          class="chat-choice"
          @click="choose(item)"
        >
          {{ item }}
        </button>
      </div>
      <div v-if="oneShot && draft.length >= 200" class="estimate">
        ≈ {{ Math.ceil(draft.length / 4).toLocaleString() }} draft tokens ·
        {{ draftBytes }} / 4,096 bytes
      </div>
      <div
        class="composer"
        v-if="!oneShot || canContinue || !finished || draft"
      >
        <button
          v-if="commands.length && !draft"
          class="chat-choice"
          aria-label="Slash commands"
          @click="choose('/')"
        >
          /
        </button>
        <textarea
          ref="editor"
          v-model="draft"
          rows="1"
          :placeholder="'Message ' + tool + '…'"
          :disabled="disabled && !(oneShot && (!finished || draft))"
          aria-label="Message the session"
          @keydown.enter.exact="enter"
        />
        <q-btn
          v-if="oneShot && !finished && !readOnly"
          flat
          dense
          no-caps
          label="Queue"
          :disable="!draft.trim()"
          @click="enqueuePrompt"
        />
        <button
          v-else
          class="send-message"
          type="button"
          aria-label="Send"
          title="Send"
          :disabled="disabled || reading || !draft.trim()"
          @click="emit('send')"
        >
          <HdSquircle :size="38" color="#097bcc" lighting="lit">
            <svg
              viewBox="0 0 24 24"
              width="21"
              height="21"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
            >
              <path d="M12 20V4m-7 7 7-7 7 7" /></svg
          ></HdSquircle>
        </button>
      </div>
      <div v-if="oneShot && finished && !canContinue" class="source-note">
        This turn is closed.
      </div>
      <div v-else-if="!oneShot" class="source-note">
        Live terminal output · Switch to Terminal for interactive prompts.
      </div>
    </div>
    <template v-if="panel">
      <div
        class="resize"
        role="separator"
        aria-orientation="vertical"
        tabindex="0"
        aria-label="Workspace width"
        aria-valuemin="32"
        aria-valuemax="67"
        :aria-valuenow="width"
        @pointerdown="$event.currentTarget.setPointerCapture($event.pointerId)"
        @pointermove="resize"
        @keydown.left.prevent="width = Math.min(67, width + 3)"
        @keydown.right.prevent="width = Math.max(32, width - 3)"
      />
      <ReviewPanel
        :nodes="nodes"
        :answer="answers.at(-1)?.text"
        :items="items"
        :tab="panel"
        :selection="selection"
        :thread="thread"
        :job="job"
        :online="online"
        :client="client"
        :api="api"
        :node="node"
        :state="state"
        @tab="show"
        @close="show('')"
        @insert="insert"
        @attach="attach"
        @delegate="handoff"
      />
    </template>
  </div>
</template>

<style scoped>
.estimate {
  text-align: right;
  color: var(--muted);
  font-size: 12px;
}
.chat-layout {
  min-width: 0;
  min-height: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  container-type: inline-size;
}
.chat-layout.expanded {
  flex-direction: row;
  gap: 8px;
}
.chat-layout .conversation {
  width: 100%;
  min-width: 0;
}
.expanded .conversation {
  flex: 1;
}
.inspector {
  width: var(--inspector);
  max-height: 80dvh;
}
.resize {
  width: 10px;
  cursor: ew-resize;
  display: grid;
  place-items: center;
  touch-action: none;
}
.resize:before {
  content: '';
  background: var(--line);
  width: 4px;
  height: 38px;
  border-radius: 4px;
}
.resize:hover:before,
.resize:focus-visible:before {
  background: var(--hd-c-link);
}
@container (max-width:730px) {
  .expanded .conversation,
  .resize {
    display: none;
  }
  .inspector {
    width: 100%;
    border: 0;
    max-height: 76dvh;
    min-height: 42dvh;
  }
}

.chat-choice {
  background: var(--hd-c-pressed);
  border: 0;
  color: var(--hd-c-link);
  cursor: pointer;
  border-radius: 9px;
  padding: 6px 10px;
  font: inherit;
  overflow-wrap: anywhere;
}
.chat-choice:hover,
.chat-choice:focus-visible {
  box-shadow: inset 0 0 0 1px currentColor;
}
.slash-list,
.chat-jobs[open] {
  max-height: 20vh;
  overflow: auto;
  overflow-wrap: anywhere;
  flex: none;
}
.slash-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-block: 6px;
}
.chat-jobs[open] {
  flex-basis: 100%;
}
.chat-jobs summary {
  cursor: pointer;
}

.send-message {
  padding: 0;
  display: grid;
  border: 0;
  background: transparent;
  color: white;
  cursor: pointer;
}
.send-message:disabled {
  opacity: 0.48;
  cursor: default;
}
.send-message:focus-visible {
  outline: 2px solid var(--hd-c-link);
  outline-offset: 3px;
}
.chat-tools,
.message-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.retry-box {
  background: var(--hd-c-pressed);
  border-radius: 12px;
  padding: 14px;
  overflow-wrap: anywhere;
}
.retry-box pre {
  max-height: 150px;
  overflow: auto;
}
.chat-tools {
  padding-bottom: 10px;
  border-bottom: 1px solid var(--hd-c-divider);
}
.chat-tools .q-field {
  flex: 1;
  min-width: 130px;
}
.message-actions {
  margin-top: 5px;
  color: var(--hd-c-link);
}

summary {
  cursor: pointer;
  font-weight: 600;
  color: var(--hd-c-link);
}
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.conversation {
  max-width: 740px;
  margin: 16px auto 0;
}
.feed {
  height: clamp(250px, 48dvh, 540px);
  overflow: auto;
  padding: 12px;
  overflow-anchor: none;
}
article {
  margin-bottom: 22px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 15px;
  line-height: 1.6;
}
article b {
  display: block;
  color: var(--hd-c-link);
  margin-bottom: 6px;
  font-size: 13px;
}
.mine {
  margin-left: auto;
  max-width: 86%;
  width: fit-content;
  background: var(--hd-c-pressed);
  border-radius: 18px 18px 4px 18px;
  padding: 12px 18px;
}
.composer {
  display: flex;
  align-items: end;
  gap: 10px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 18px;
  padding: 12px;
}
.composer:focus-within {
  border-color: var(--hd-c-link);
}
textarea {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: none;
  color: inherit;
  font: inherit;
  font-size: 16px;
  resize: none;
  max-height: min(200px, 25dvh);
  line-height: 1.5;
  padding: 7px 4px;
}
.chat-header,
.composer-tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 13px;
  color: var(--muted);
}
.composer-tools :deep(.prompt-file) {
  flex: 1 1 210px;
}
.chat-header .chat-utilities {
  margin-left: auto;
}
.chat-header .chat-utilities[open] {
  width: 100%;
}
.usage {
  font-size: 12px;
  color: var(--muted);
}
.working {
  color: var(--hd-c-link);
}
.latest {
  display: block;
  margin: 0 auto 6px;
  border: 1px solid var(--line);
  border-radius: 16px;
  padding: 5px 14px;
  color: var(--ink);
  background: var(--hd-c-pressed);
  cursor: pointer;
}
@media (pointer: coarse) {
  .message-actions .q-btn {
    min-height: 40px;
  }
  .feed {
    padding-inline: 4px;
  }
  .composer {
    padding: 8px;
  }
}

.chat-utilities {
  font-size: 13px;
  margin: 0 0 6px;
  text-align: right;
}
.chat-utilities summary {
  display: inline-flex;
  align-items: center;
  padding: 4px 0;
  color: var(--muted);
  font-weight: 500;
}
.chat-utilities summary:after {
  content: '＋';
  margin-left: 6px;
}
.chat-utilities[open] summary:after {
  content: '−';
}
.chat-tools {
  margin-top: 10px;
}
.author {
  display: flex;
  align-items: center;
  gap: 10px;
  font-weight: 600;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.workspace .author small {
  color: var(--muted);
  font-size: 13px;
  font-weight: 400;
  text-transform: none;
  letter-spacing: 0;
}
.feed article {
  font-size: 16px;
  line-height: 1.65;
  margin-bottom: 14px;
}
.feed details {
  padding: 10px 14px;
  border: 1px solid var(--line);
  border-radius: 12px;
  font-size: 14px;
  background: color-mix(in srgb, var(--canvas) 45%, transparent);
}
.feed details summary {
  color: var(--ink);
}
.source-note {
  text-align: center;
  font-size: 12px;
  color: var(--muted);
  margin: 10px 0 0;
}
.message-actions {
  font-size: 12px;
  line-height: 1;
}
.message-actions .q-btn {
  color: var(--muted);
  min-height: 22px;
}
@media (hover: hover) {
  article:not(:hover, :focus-within) .message-actions {
    opacity: 0;
  }
}
</style>
