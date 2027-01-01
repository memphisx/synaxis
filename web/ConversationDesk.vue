<script setup>
import { ref, computed } from 'vue'
import {
  destinations,
  portablePrompt,
  branchTree,
  inventory,
  retained,
  launchFor,
  handoff,
} from './conversationIndex.js'
import MessageText from './MessageText.vue'
import ChangePreview from './ChangePreview.vue'
import { createPatch } from 'diff'
import ProviderAvatar from './ProviderAvatar.vue'
const props = defineProps({
  nodes: Object,
  prompts: Object,
  job: Object,
  client: String,
  api: Function,
  state: Object,
  messages: Array,
})
const emit = defineEmits(['visit', 'sent'])
const open = ref(false),
  mode = ref('Chats'),
  query = ref(''),
  targets = ref([]),
  input = ref(''),
  busy = ref(false),
  error = ref(''),
  confirm = ref(false)
const sending = computed(() => ['Parallel', 'Handoff'].includes(mode.value))
const profiles = ref(false)
const all = computed(() =>
  open.value
    ? [
        ...inventory(props.nodes, props.prompts),
        ...(sending.value ? destinations(props.nodes) : []),
      ]
    : [],
)
const rows = computed(() => {
  if (!open.value) return []
  if (sending.value && profiles.value)
    return all.value.filter(
      (r) =>
        !r.history &&
        [r.client, r.title, r.summary]
          .join(' ')
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()),
    )
  return inventory(props.nodes, props.prompts, query.value)
})
const tree = computed(() => branchTree(rows.value))
const selected = computed(() =>
  all.value.filter((r) => targets.value.includes(r.key)),
)
function changeScope() {
  profiles.value = !profiles.value
  query.value = ''
}
const bytes = computed(() => new TextEncoder().encode(input.value).length)
const result = computed(() =>
  (props.state.parallel || []).map((r) => {
    const job = props.nodes[r.client]?.Sessions?.find((s) => s.ID === r.id)
    return { ...r, job, reply: job ? retained(job).reply : '' }
  }),
)
const ready = computed(() =>
  result.value.filter((r) => r.job?.Status === 'exited' && r.reply),
)
const compareIndex = ref(1)
const diff = computed(() =>
  ready.value.length >= 2 && ready.value[compareIndex.value]
    ? createPatch(
        'Replies',
        ready.value[0].reply,
        ready.value[compareIndex.value].reply,
        ready.value[0].title,
        ready.value[compareIndex.value].title,
        { timeout: 150, maxEditLength: 3000 },
      )
    : '',
)
function browse() {
  open.value = true
  choose('Chats')
}
function choose(m) {
  compareIndex.value = 1
  profiles.value = false
  mode.value = m
  query.value = ''
  targets.value = []
  confirm.value = false
  error.value = ''
  input.value =
    m === 'Handoff'
      ? handoff(props.messages, props.job.Tool)
      : props.state.draft || ''
}
function toggle(row) {
  const i = targets.value.indexOf(row.key)
  if (i >= 0) targets.value.splice(i, 1)
  else if (mode.value === 'Handoff') targets.value = [row.key]
  else if (targets.value.length < 4) targets.value.push(row.key)
}
function visit(client, id) {
  open.value = false
  emit('visit', client, id)
}
async function launch() {
  if (busy.value) return
  error.value = ''
  try {
    const choices = selected.value
    if (
      choices.length !== targets.value.length ||
      choices.length < (mode.value === 'Handoff' ? 1 : 2) ||
      choices.length > 4
    )
      throw Error('Review the selected sessions again.')
    const requests = choices.map((row) =>
      mode.value === 'Handoff'
        ? portablePrompt(row, props.nodes[row.client], input.value)
        : launchFor(row, input.value),
    )
    if (!confirm.value) {
      confirm.value = true
      return
    }
    busy.value = true
    const batches = await Promise.all(
      requests.map(async (cmd) => {
        const entry = {
          client: cmd.Node,
          title: cmd.Tool + ' · ' + cmd.Profile + ' · ' + cmd.Node,
        }
        try {
          const id = await props.api(cmd)
          emit('sent', cmd.Node, id, cmd.Input, cmd.Attachments)
          return { ...entry, id }
        } catch (e) {
          return { ...entry, error: e.message }
        }
      }),
    )
    props.state.parallel = batches
    choose('Results')
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <button class="chat-choice" @click="browse">Conversations</button>
  <q-dialog v-model="open" :persistent="busy">
    <q-card class="desk">
      <header>
        <strong>Conversations</strong
        ><q-btn
          dense
          flat
          no-caps
          label="Close"
          v-close-popup
          :disable="busy"
        />
      </header>
      <nav>
        <q-btn
          v-for="tab in ['Chats', 'Branches', 'Handoff', 'Parallel', 'Results']"
          :key="tab"
          dense
          flat
          no-caps
          :aria-pressed="mode === tab"
          :label="tab"
          @click="choose(tab)"
          :disable="busy"
        />
      </nav>
      <template v-if="mode === 'Results'">
        <p v-if="!result.length">
          Send a prompt with Handoff or Parallel to compare responses here.
        </p>
        <div class="responses">
          <section v-for="(r, i) in result" :key="i">
            <b>{{ r.title }}</b>
            <p v-if="r.error" role="alert">{{ r.error }}</p>
            <template v-else>
              <p>
                {{ r.job?.Status || 'Awaiting report' }} · {{ r.id.slice(-6) }}
                <button v-if="r.job" @click="visit(r.client, r.id)">
                  Open chat
                </button>
              </p>
              <MessageText v-if="r.reply" :text="r.reply" />
            </template>
          </section>
        </div>
        <div v-if="ready.length > 2">
          Compare {{ ready[0].title }} with
          <button
            v-for="(r, i) in ready.slice(1)"
            :key="r.id"
            :aria-pressed="compareIndex === i + 1"
            @click="compareIndex = i + 1"
          >
            {{ r.title }}
          </button>
        </div>
        <details v-if="diff">
          <summary>Compare replies line by line</summary>
          <ChangePreview :text="diff" />
        </details>
      </template>
      <template v-else>
        <template v-if="mode === 'Handoff' || mode === 'Parallel'">
          <p>
            {{
              mode === 'Handoff'
                ? 'Review the text and choose one destination. Only this text transfers.'
                : 'Choose two to four destinations. Each receives the same prompt in a new session.'
            }}
            Uses each selected session’s profile, options and directory. Agents
            sharing a workspace may edit the same files.
          </p>
          <q-input
            dense
            outlined
            type="textarea"
            label="Shared prompt"
            :readonly="confirm"
            v-model="input"
            :hint="
              mode === 'Handoff' && bytes > 4096
                ? Math.ceil(bytes / 1024) + ' KiB · Sent as conversation.txt'
                : bytes + ' / 4096 bytes'
            "
          />
          <div v-if="error" role="alert">{{ error }}</div>
          <div class="actions">
            <q-btn
              flat
              no-caps
              v-if="confirm"
              label="Edit"
              @click="confirm = false"
              :disable="busy"
            />
            <q-btn
              color="primary"
              no-caps
              :label="
                confirm
                  ? 'Send to ' + selected.length
                  : 'Review destinations · ' + selected.length
              "
              :loading="busy"
              @click="launch"
            />
          </div>
          <div v-if="confirm" v-for="r in selected" :key="r.key" class="record">
            <b>{{ r.client }} · {{ r.job.Tool }} / {{ r.job.Profile }}</b
            ><small
              >{{ r.job.WorkDir || 'Default directory' }} ·
              {{ r.job.OneShot.Model || 'Default model' }}</small
            >
          </div>
        </template>
        <template v-if="!confirm">
          <q-btn
            v-if="sending"
            flat
            dense
            no-caps
            :label="
              profiles
                ? 'Use existing session settings'
                : 'Choose a client profile instead'
            "
            @click="changeScope"
          />
          <q-input
            dense
            outlined
            v-model="query"
            :placeholder="
              profiles
                ? 'Find a client or profile'
                : 'Search retained chats on all clients'
            "
            aria-label="Search retained chats"
            maxlength="200"
          />
          <p v-if="!rows.length">
            {{
              profiles ? 'No available profiles.' : 'No matching conversations.'
            }}
          </p>
          <div v-if="mode === 'Branches'">
            <button
              v-for="h in tree"
              :key="h.key"
              class="record branch"
              :style="{
                marginLeft: Math.min(4, h.depth) * 14 + 'px',
                width: 'calc(100% - ' + Math.min(4, h.depth) * 14 + 'px)',
              }"
              @click="visit(h.client, h.s.ID)"
            >
              <strong
                >{{ h.s.Parent ? '│' : h.s.BranchedFrom ? '↳' : '●' }}
                {{ h.client }} · {{ h.s.Tool }} · {{ h.s.ID.slice(-6) }}</strong
              >
              <small v-if="!h.s.Parent && h.s.BranchedFrom"
                >From {{ h.s.BranchedFrom.slice(-6) }}</small
              >
              <span>{{
                (h.prompt || h.reply || h.s.Status).slice(0, 120)
              }}</span>
            </button>
          </div>
          <template v-else
            ><div v-for="row in rows" :key="row.key">
              <button
                class="record"
                :aria-pressed="targets.includes(row.key)"
                @click="
                  mode === 'Chats' ? visit(row.client, row.job.ID) : toggle(row)
                "
                :disabled="mode !== 'Chats' && !nodes[row.client].Online"
              >
                <strong
                  ><ProviderAvatar :tool="row.job.Tool" :size="24" />
                  {{ row.title }}</strong
                >
                <small
                  >{{ row.client }} · {{ row.job.Tool }} /
                  {{ row.job.Profile }} · {{ row.job.Status }} ·
                  {{ row.job.WorkDir }}</small
                >
                <span>{{ row.summary }}</span>
              </button>
            </div></template
          >
        </template></template
      >
    </q-card></q-dialog
  >
</template>
<style scoped>
.chat-choice {
  background: var(--hd-c-pressed);
  border-radius: 9px;
  color: var(--hd-c-link);
  padding: 6px 10px;
  font: inherit;
}
.chat-choice:focus-visible,
.chat-choice:hover {
  box-shadow: inset 0 0 0 1px currentColor;
}
.desk {
  width: 840px;
  max-width: 96vw;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow: auto;
}
.desk > * {
  flex-shrink: 0;
}
header,
nav,
.actions,
strong {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
header {
  justify-content: space-between;
  font-size: 17px;
}
.actions {
  justify-content: flex-end;
}
button {
  color: var(--hd-c-link);
  cursor: pointer;
  border: 0;
  background: none;
}
.record {
  display: grid;
  gap: 4px;
  padding: 10px;
  border-top: 1px solid var(--line);
  width: 100%;
  text-align: left;
  color: inherit;
  overflow-wrap: anywhere;
}
.record span,
small {
  color: var(--muted);
  font-size: 13px;
}
[aria-pressed='true'],
.record:hover {
  background: color-mix(in srgb, var(--hd-c-link) 12%, transparent);
  border-radius: 9px;
}
.responses {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
  gap: 12px;
}
section {
  min-width: 0;
  overflow-wrap: anywhere;
}
</style>
