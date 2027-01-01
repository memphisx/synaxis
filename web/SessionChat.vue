<script setup>
import { HdSquircle } from '@etesian-design/vue'
import ProviderAvatar from './ProviderAvatar.vue'
import TranscriptDialog from './TranscriptDialog.vue'
import ChangePreview from './ChangePreview.vue'
import Dictation from './Dictation.vue'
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
import { chatCommands } from './chatCommands.js'
import { runEvents } from './runEvents.js'
const MessageText = defineAsyncComponent(() => import('./MessageText.vue'))
const props = defineProps({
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
const emit = defineEmits(['reload-history', 'send', 'restart', 'retry'])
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
      if (turn.prompt) messages.push({ mine: true, text: turn.prompt })
      if (turn.truncated)
        messages.push({
          label: 'Partial history',
          text: 'The start of this turn is outside the retained output window.',
        })
      messages.push(...runEvents(turn.raw, props.tool, turn.finished))
      return messages
    })
  const rows = chatMessages(props.turns, props.output)
  return props.tool === 'Codex'
    ? rows.flatMap((m) => (m.mine ? m : codexScreen(m.text)))
    : rows
})
const fork = ref('')
const editingFork = ref(false)
const forkBytes = computed(() => new TextEncoder().encode(fork.value).length)
function selectReply(message) {
  fork.value = forkDraft(messages.value, message, props.tool)
  editingFork.value = true
}
const query = ref('')
const editor = ref()
const visible = computed(() => filterChat(messages.value, query.value))
function download() {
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
  <div class="conversation">
    <div class="chat-header">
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
          with the original session. This can repeat changes and incur charges.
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
      <article
        v-for="(message, i) in visible"
        :key="i"
        :class="{ mine: message.mine }"
      >
        <div v-if="message.label === 'Reported usage'" class="usage">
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
          <div class="message-actions">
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
    <div class="composer-tools">
      <PromptImage
        v-if="imageEnabled && canContinue"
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
    <div class="composer" v-if="!oneShot || canContinue || !finished || draft">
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
      <button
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
</template>

<style scoped>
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
