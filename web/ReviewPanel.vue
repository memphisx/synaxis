<script setup>
import { computed, ref, watch } from 'vue'
import { exportFile, Notify } from 'quasar'
import { createPatch } from 'diff'
import { nativeDownload, gitChanges, inspect, matchPath } from './review.js'
import { copyText } from './copy.js'
import DocumentPreview from './DocumentPreview.vue'
import ArtifactView from './ArtifactView.vue'
import ChangePreview from './ChangePreview.vue'
import { runEvents } from './runEvents.js'
import MessageText from './MessageText.vue'
import { turnTotals } from './conversationIndex.js'
import SessionUsage from './SessionUsage.vue'
const props = defineProps({
  nodes: Object,
  answer: String,
  job: Object,
  node: Object,
  api: Function,
  client: String,
  state: Object,
  items: Object,
  thread: Array,
  tab: String,
  online: Boolean,
  selection: Object,
})
const emit = defineEmits(['close', 'insert', 'tab', 'attach', 'delegate'])
const totals = computed(() => turnTotals(props.node.Sessions, props.thread))
const quotas = computed(() => {
  if (props.job.ChatLimits?.length) return props.job.ChatLimits
  const matches = [props.node.Check, ...(props.node.SignIns || [])].filter(
    (v) =>
      v?.Tool === props.job.Tool &&
      v.Profile === props.job.Profile &&
      v.Quotas?.length,
  )
  return (
    matches.sort((a, b) => Date.parse(b.At) - Date.parse(a.At))[0]?.Quotas || []
  )
})
const live = ref(false)
const current = ref(),
  directory = ref(''),
  entries = ref([]),
  filter = ref(''),
  partial = ref(false),
  busy = ref(false),
  error = ref(''),
  git = ref(null),
  branch = ref(''),
  line = ref(),
  note = ref(''),
  turn = ref(0),
  range = ref('')
const other = ref(null)
const searchText = ref(''),
  results = ref(null)
watch(
  () => props.job.Capture?.ID,
  (id) => {
    if (!id || props.state.checkpoints.some((s) => s.ID === id)) return
    const snap = props.job.Capture
    props.state.checkpoints = [
      {
        ...snap,
        at: 'Before turn · ' + new Date(snap.At).toLocaleTimeString(),
      },
      ...props.state.checkpoints.slice(0, 1),
    ]
  },
  { immediate: true },
)
async function openHit(hit) {
  await load('read', hit.Path)
  if (current.value?.path === hit.Path) {
    range.value = String(hit.Line)
    current.value.focusLine = hit.Line
  }
}
const peers = computed(() =>
  Object.entries(props.nodes || {}).flatMap(([client, node]) =>
    (node.Sessions || [])
      .filter(
        (s) =>
          s.OneShot &&
          s.Status === 'exited' &&
          s.Output &&
          !(client === props.client && s.ID === props.job.ID),
      )
      .map((s) => ({ client, job: s })),
  ),
)
function compareAnswer({ client, job }) {
  const replies = runEvents(job.Output, job.Tool, true).filter(
    (m) => m.label === job.Tool && !m.detail,
  )
  if (!replies.length) {
    error.value = 'No retained reply for this session.'
    return
  }
  error.value = ''
  other.value = { client, job, text: replies.at(-1).text }
}
const tabs = computed(() => [
  'Changes',
  ...(props.node.CanInspectFiles && props.job.WorkDir ? ['Files'] : []),
  'Activity',
  'Artifacts',
  'Compare',
  'Saved',
])
const changes = computed(
  () =>
    git.value ??
    props.items.changes.filter((x) => !turn.value || x.turn === turn.value),
)
const files = computed(() =>
  entries.value.filter((x) => matchPath(filter.value || '', x)),
)
function scope(n) {
  git.value = null
  turn.value = n
}
function select(item) {
  live.value = false
  current.value = item
  line.value = null
  note.value = ''
  range.value = ''
  error.value = ''
}
function switchTab(t) {
  select(null)
  emit('tab', t)
}
watch(
  () => props.selection,
  (x) => {
    if (x) select(x)
  },
  { immediate: true },
)
async function load(operation, path = '') {
  if (busy.value) return
  select(null)
  busy.value = true
  if (operation === 'diff') git.value = null
  try {
    const requestedTab = props.tab
    if (operation === 'read' && /\.(png|jpe?g|webp|pdf)$/i.test(path))
      operation = 'media'
    const { text, version, media } = await inspect(
      props.api,
      props.job,
      props.client,
      operation,
      path,
      operation === 'search' ? searchText.value : branch.value,
    )
    if (requestedTab !== props.tab) return
    if (media)
      select({
        path,
        media,
        mime: media.startsWith('JVBER')
          ? 'application/pdf'
          : media.startsWith('iVBOR')
            ? 'image/png'
            : media.startsWith('UklG')
              ? 'image/webp'
              : 'image/jpeg',
        source: 'Workspace',
      })
    else if (operation === 'search') results.value = JSON.parse(text)
    else if (operation === 'list') {
      const data = JSON.parse(text)
      entries.value = data.Names || []
      partial.value = data.Partial
      directory.value = path
      filter.value = ''
    } else if (operation === 'diff') git.value = gitChanges(text)
    else if (operation === 'preview')
      select({ path: 'index.html', text, source: 'Preview' })
    else select({ path, text, version, source: 'Workspace' })
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
watch(
  () => props.tab,
  (t) => {
    if (t === 'Files' && !entries.value.length) load('list')
  },
  { immediate: true },
)
function reviewed(item) {
  return props.state.reviewed.some(
    (x) => x.path === item.path && x.text === item.text,
  )
}
function mark(item) {
  if (reviewed(item))
    props.state.reviewed = props.state.reviewed.filter(
      (x) => x.path !== item.path || x.text !== item.text,
    )
  else props.state.reviewed = [...props.state.reviewed.slice(-49), item]
}
function save(x) {
  props.state.library = [
    ...props.state.library.slice(-19),
    { ...x, at: new Date().toLocaleTimeString() },
  ]
  Notify.create('Snapshot saved for this chat in this tab.')
}
function compare(before, after) {
  const text = createPatch(
    after.path,
    before.text,
    after.text,
    before.at || 'Earlier',
    'Current',
    { timeout: 200, maxEditLength: 4000 },
  )
  if (text === undefined) {
    error.value = 'Comparison too large.'
    return
  }
  select({
    text,
    path: after.path,
    patch: true,
    source: 'Comparison',
    restore:
      before.version && after.version
        ? { version: before.version, expected: after.version, at: before.at }
        : null,
  })
}
const confirming = ref(false)
const hunk = ref(null)
function confirmRestore(value = null) {
  hunk.value = value
  confirming.value = true
}
async function checkpoint(snapshot, path) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  const read = (operation, input = '') =>
    inspect(props.api, props.job, props.client, operation, input, '', {
      version: snapshot?.ID,
    })
  try {
    if (path) {
      const before = await read('snapshot-file', path)
      const after = await read('read', path)
      if (props.tab === 'Saved')
        compare({ ...before, path, at: snapshot.at }, { ...after, path })
    } else {
      const report = JSON.parse(
        (await read(snapshot ? 'snapshot-status' : 'snapshot')).text,
      )
      if (snapshot) Object.assign(snapshot, report, { checked: true })
      else
        props.state.checkpoints = [
          { ...report, at: new Date().toLocaleTimeString() },
          ...props.state.checkpoints.slice(0, 1),
        ]
    }
  } catch {
    error.value = snapshot
      ? 'Could not read this checkpoint. It may have expired or the file may be unavailable.'
      : 'Could not capture tracked text files. Check the Git root and repository size.'
  } finally {
    busy.value = false
  }
}
async function restore() {
  const item = current.value
  confirming.value = false
  busy.value = true
  try {
    await inspect(
      props.api,
      props.job,
      props.client,
      hunk.value ? 'restore-hunk' : 'restore',
      item.path,
      '',
      { ...item.restore, hunk: hunk.value },
    )
    Notify.create('Restored ' + item.path)
    busy.value = false
    await load('read', item.path)
  } catch {
    error.value =
      'Restore unconfirmed. Reopen the file and check for other edits or running sessions. Versions expire after one hour or a client restart.'
  } finally {
    busy.value = false
  }
}
function comment() {
  emit(
    'insert',
    'Review ' +
      current.value.path +
      ' (' +
      (line.value.kind === 'removed' ? 'old ' : '') +
      'line ' +
      (line.value.next || line.value.old) +
      ')\n> ' +
      line.value.line +
      '\n' +
      note.value,
  )
}
function quote() {
  const file = current.value
  if (!range.value) return emit('insert', '@' + file.path)
  const m = /^(\d+)(?:-(\d+))?$/.exec(range.value)
  const rows = file.text.split('\n')
  if (
    !m ||
    Number(m[1]) < 1 ||
    Number(m[2] || m[1]) < Number(m[1]) ||
    Number(m[2] || m[1]) > rows.length
  ) {
    error.value = 'Use a line number or range such as 4-12.'
    return
  }
  emit(
    'insert',
    '@' +
      file.path +
      ':' +
      range.value +
      '\n' +
      rows.slice(Number(m[1]) - 1, Number(m[2] || m[1])).join('\n'),
  )
}
function download(x) {
  if (
    nativeDownload(x.path.split('/').at(-1) + (x.patch ? '.patch' : ''), x.text)
  )
    return
  if (
    exportFile(
      x.path.split('/').at(-1) + (x.patch ? '.patch' : ''),
      x.text,
      'text/plain',
    ) !== true
  )
    error.value = 'Download unavailable on this device.'
}

watch([live, () => current.value?.source], ([enabled, source], _, clean) => {
  if (!enabled || source !== 'Preview') return
  let cancelled = false,
    loading = false
  const timer = setInterval(async () => {
    if (cancelled || loading || document.hidden) return
    loading = true
    try {
      const { text } = await inspect(
        props.api,
        props.job,
        props.client,
        'preview',
      )
      if (!cancelled && current.value.text !== text)
        current.value = { ...current.value, text }
    } catch {
      if (!cancelled) {
        live.value = false
        error.value = 'Refresh stopped. Check the preview server.'
      }
    } finally {
      loading = false
    }
  }, 5000)
  clean(() => {
    cancelled = true
    clearInterval(timer)
  })
})
const prior = computed(() =>
  props.state.library.filter(
    (x) =>
      !x.patch &&
      !current.value?.patch &&
      x.path === current.value?.path &&
      x.text !== current.value?.text,
  ),
)
</script>
<template>
  <aside aria-label="Session workspace" class="inspector">
    <header>
      <strong>Session workspace</strong
      ><button :aria-pressed="tab === 'Usage'" @click="switchTab('Usage')">
        Usage</button
      ><button aria-label="Close workspace" @click="emit('close')">
        Close
      </button>
    </header>
    <nav>
      <button
        v-for="name in tabs"
        :key="name"
        :aria-pressed="tab === name"
        @click="switchTab(name)"
      >
        {{ name }}
      </button>
    </nav>
    <div class="content">
      <p v-if="busy" role="status">Reading workspace…</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <template v-if="current">
        <div class="path">
          <button @click="select(null)" :aria-label="'Back to ' + tab">←</button
          ><strong>{{ current.path }}</strong>
          <small
            >{{ current.source || 'Artifact' }}
            {{ current.turn ? ' · Turn ' + current.turn : '' }}</small
          >
        </div>
        <DocumentPreview
          v-if="current.media"
          :data="current.media"
          :mime="current.mime"
          :name="current.path"
        />
        <template v-else>
          <div class="actions">
            <button v-if="!current.patch" @click="save(current)">
              Save version
            </button>
            <button v-if="current.patch" @click="mark(current)">
              {{ reviewed(current) ? '✓ Reviewed' : 'Mark reviewed' }}
            </button>
            <button
              v-if="
                job.CanContinue &&
                node.CanAttach &&
                (['Codex', 'Synaxis'].includes(job.Tool) ||
                  job.OneShot.ACP ||
                  (job.Tool === 'Claude Code' &&
                    node.Host?.Options?.[job.Tool]?.ImageStream))
              "
              @click="emit('attach', current)"
            >
              Attach
            </button>
            <q-btn
              flat
              dense
              no-caps
              label="More"
              aria-label="More file actions"
              ><q-menu auto-close
                ><q-list dense
                  ><q-item clickable @click="download(current)">Download</q-item
                  ><q-item clickable @click="copyText(current.text)"
                    >Copy contents</q-item
                  ><q-item clickable @click="emit('delegate', current)"
                    >Ask another agent</q-item
                  ></q-list
                ></q-menu
              ></q-btn
            >
          </div>
          <button v-for="v in prior" :key="v.at" @click="compare(v, current)">
            Compare with {{ v.at }}
          </button>
          <template v-if="current.patch">
            <template v-if="current.restore && node.CanRestoreFiles">
              <button
                :disabled="busy || job.Status === 'running'"
                @click="confirmRestore()"
              >
                Restore earlier version
              </button>
              <q-dialog v-model="confirming"
                ><q-card
                  ><q-card-section
                    ><span v-if="hunk"
                      >Restore the hunk starting at current line
                      {{ hunk[2] }} in {{ current.path }} from
                      {{ current.restore.at }}? Other hunks will stay
                      unchanged.</span
                    ><span v-else
                      >Replace {{ current.path }} with the version saved at
                      {{ current.restore.at }}? This reverses the changes shown
                      in the comparison.</span
                    ></q-card-section
                  ><q-card-actions align="right"
                    ><q-btn flat label="Cancel" v-close-popup /><q-btn
                      color="negative"
                      :label="hunk ? 'Restore hunk' : 'Restore file'"
                      @click="restore" /></q-card-actions></q-card
              ></q-dialog>
            </template>
            <ChangePreview
              interactive
              :text="current.text"
              :restorable="
                node.CanCheckpoint &&
                !!current.restore &&
                node.CanRestoreFiles &&
                !busy &&
                job.Status !== 'running'
              "
              @restore="confirmRestore"
              @comment="line = $event"
            />
            <div v-if="line" class="actions">
              <q-input
                dense
                outlined
                class="col"
                v-model="note"
                :aria-label="'Comment on line ' + (line.next || line.old)"
                :placeholder="'Comment on line ' + (line.next || line.old)"
                @keydown.enter="note.trim() && comment()"
              />
              <button :disabled="!note.trim()" @click="comment">
                Add to draft
              </button>
            </div>
          </template>
          <template v-else>
            <div class="actions" v-if="current.source === 'Workspace'">
              <q-input
                dense
                outlined
                class="col"
                aria-label="Lines (optional)"
                placeholder="4-12"
                v-model="range"
              />
              <button @click="quote">
                {{ range ? 'Quote lines' : 'Reference file' }}
              </button>
            </div>
            <q-toggle
              v-if="current.source === 'Preview'"
              v-model="live"
              dense
              label="Refresh every 5 seconds" />
            <ArtifactView :key="current.path" :item="current"
          /></template>
        </template>
      </template>
      <template v-else-if="tab === 'Changes'">
        <div class="actions">
          <button :aria-pressed="git === null && !turn" @click="scope(0)">
            Conversation
          </button>
          <button
            :aria-pressed="git === null && !!turn"
            @click="scope(thread.length)"
          >
            Last turn
          </button>
        </div>
        <div
          class="actions"
          v-if="node.CanInspectFiles && node.GitMode && job.WorkDir"
        >
          <q-input
            dense
            outlined
            class="col"
            aria-label="Local branch"
            placeholder="HEAD"
            v-model="branch"
          />
          <button :disabled="busy" @click="load('diff')">
            Compare checkout
          </button>
        </div>
        <p v-if="git !== null">
          Tracked working tree changes, including edits outside this chat.
        </p>
        <p v-if="!changes.length && !busy">
          {{
            git !== null
              ? 'No visible tracked changes.'
              : 'No file changes reported in this selection.'
          }}
        </p>
        <button
          v-for="(item, i) in changes"
          :key="i"
          class="entry"
          @click="select(item)"
        >
          <b>{{ reviewed(item) ? '✓ ' : '' }}{{ item.path }}</b
          ><small
            >{{ item.source }}
            {{ item.turn ? ' · Turn ' + item.turn : '' }}</small
          >
        </button>
      </template>
      <template v-else-if="tab === 'Files'">
        <form
          class="actions"
          v-if="node.CanCheckpoint && node.GitMode"
          @submit.prevent="load('search')"
        >
          <q-input
            dense
            outlined
            class="col"
            v-model="searchText"
            aria-label="Search tracked files"
            placeholder="Search tracked files"
            @update:model-value="results = null"
          />
          <button :disabled="busy || !searchText.trim()">Search</button>
          <button v-if="results" type="button" @click="results = null">
            Browse
          </button>
        </form>
        <template v-if="results">
          <small
            >{{ results.Hits?.length || 0 }} matches ·
            {{ results.Scanned }} text files
            {{ results.Partial ? '· Partial results' : '' }}</small
          >
          <button
            class="entry"
            v-for="hit in results.Hits"
            :key="hit.Path + ':' + hit.Line"
            @click="openHit(hit)"
          >
            <strong>{{ hit.Path }} · {{ hit.Line }}</strong
            ><span>{{ hit.Text }}</span>
          </button>
        </template>
        <template v-else>
          <div class="actions">
            <button
              :disabled="!directory || busy"
              @click="load('list', directory.split('/').slice(0, -1).join('/'))"
            >
              ↑ Up
            </button>
            <button @click="load('list', directory)">Refresh</button
            ><button
              @click="
                emit(
                  'insert',
                  '@' + (directory ? directory + '/' : job.WorkDir),
                )
              "
            >
              Reference folder</button
            ><small>{{ directory || job.WorkDir }}</small>
          </div>
          <q-input
            dense
            outlined
            clearable
            v-model="filter"
            aria-label="Find in folder"
            placeholder="Find in folder"
            @clear="filter = ''"
          />
          <p v-if="partial">Partial listing · first 256 visible entries</p>
          <p v-if="!files.length && !busy">No matching entries.</p>
          <button
            v-for="f in files"
            :key="f"
            class="entry"
            @click="
              load(
                f.endsWith('/') ? 'list' : 'read',
                (directory ? directory + '/' : '') + f.replace(/\/$/, ''),
              )
            "
          >
            {{ f }}
          </button></template
        >
      </template>
      <template v-else-if="tab === 'Activity'">
        <template v-if="items.plan.length"
          ><h4>Plan</h4>
          <div v-for="(s, i) in items.plan" :key="i" class="entry">
            {{
              s.status === 'completed'
                ? '✓'
                : s.status === 'pending'
                  ? '○'
                  : '◉'
            }}
            {{ s.step || s.content }}
            <button
              @click="
                emit('delegate', {
                  path: 'plan step',
                  text: s.step || s.content,
                })
              "
            >
              Delegate review
            </button>
          </div>
          <button
            @click="
              emit('insert', 'Please revise the plan before proceeding. ')
            "
          >
            Request changes
          </button></template
        >
        <p v-if="!items.activity.length">No tool activity reported.</p>
        <details v-for="(m, i) in items.activity" :key="i">
          <summary>{{ m.label }} · {{ m.turn }}</summary>
          <pre>{{ m.text }}</pre>
          <button @click="emit('insert', m.label + '\n' + m.text)">
            Quote result
          </button>
        </details>
      </template>
      <template v-else-if="tab === 'Artifacts'">
        <button class="entry" v-if="node.ChatPreview" @click="load('preview')">
          Client preview · static HTML
        </button>
        <p v-if="!items.artifacts.length">
          Code blocks from replies will appear here.
        </p>
        <button
          v-for="x in items.artifacts"
          :key="x.path"
          class="entry"
          @click="select(x)"
        >
          {{ x.path }} · Turn {{ x.turn }}
        </button>
      </template>
      <template v-else-if="tab === 'Compare'">
        <template v-if="other">
          <button @click="other = null">← Conversations</button>
          <div class="comparison">
            <div v-if="answer">
              <h4>{{ job.Tool }} · {{ client }}</h4>
              <MessageText :text="answer" />
            </div>
            <div>
              <h4>{{ other.job.Tool }} · {{ other.client }}</h4>
              <small v-if="other.job.Offset">Partial history</small
              ><MessageText :text="other.text" />
            </div>
          </div>
          <button
            @click="
              emit(
                'insert',
                other.job.Tool +
                  ' on ' +
                  other.client +
                  ' wrote:\n' +
                  other.text,
              )
            "
          >
            Quote in draft
          </button>
          <button
            v-if="answer"
            @click="
              compare(
                { text: other.text, at: other.client },
                { path: 'Replies', text: answer },
              )
            "
          >
            Compare lines
          </button>
        </template>
        <template v-else>
          <p>
            {{
              peers.length
                ? 'Choose a completed conversation to compare the latest retained replies.'
                : 'No other completed conversations available.'
            }}
          </p>
          <button
            class="entry"
            v-for="peer in peers"
            :key="peer.client + peer.job.ID"
            @click="compareAnswer(peer)"
          >
            <strong>{{ peer.job.Tool }} · {{ peer.job.Profile }}</strong
            ><span>{{ peer.client }} · {{ peer.job.ID.slice(-6) }}</span
            ><small>{{ peer.job.WorkDir }}</small>
          </button>
        </template></template
      >
      <template v-else-if="tab === 'Saved'">
        <template v-if="node.CanCheckpoint && node.GitMode && job.WorkDir">
          <p v-if="job.Capture && !job.Capture.ID">
            Automatic checkpoint unavailable for this turn. Check the Git root
            and project size.
          </p>
          <button
            :disabled="busy || job.Status === 'running'"
            @click="checkpoint()"
          >
            Capture project checkpoint
          </button>
          <small
            >Tracked text files only · Last two checkpoints per client · 1
            hour</small
          >
          <div class="entry" v-for="snap in state.checkpoints" :key="snap.ID">
            <strong
              >{{ snap.at }} · {{ snap.Count }} files ·
              {{ snap.Skipped }} skipped</strong
            >
            <button :disabled="busy" @click="checkpoint(snap)">
              Check for changes
            </button>
            <span v-if="snap.checked && !snap.Changed?.length"
              >No changes in readable files</span
            >
            <button
              v-for="path in snap.Changed"
              :key="path"
              :disabled="busy"
              @click="checkpoint(snap, path)"
            >
              {{ path }}
            </button>
            <small v-for="path in snap.Unavailable" :key="path"
              >Unavailable · {{ path }}</small
            >
          </div>
        </template>
        <p
          v-if="
            !state.checkpoints.length &&
            !state.library.length &&
            !state.pins.length
          "
        >
          Pin a reply or save a version to keep it in this tab.
        </p>
        <button
          v-for="(x, i) in state.library"
          :key="i"
          class="entry"
          @click="select(x)"
        >
          {{ x.path }} · {{ x.at }}
        </button>
        <div v-for="(x, i) in state.pins" :key="i" class="entry">
          <pre>{{ x }}</pre>
          <button @click="emit('insert', x)">Quote</button
          ><button @click="state.pins.splice(i, 1)">Unpin</button>
        </div>
      </template>
      <template v-else>
        <h4>{{ job.Tool }} · {{ job.Profile }}</h4>
        <p>
          {{ job.OneShot?.Model || job.ChatState?.Model || 'Provider default' }}
          · {{ job.OneShot?.Effort || 'Default effort' }}
        </p>
        <div v-for="q in quotas" :key="q.Label || q.Minutes" class="entry">
          <b>{{ q.Label || q.Minutes + ' min' }} · {{ q.Used }}% used</b>
          <progress :value="q.Used" max="100" aria-label="Quota used" />
          <small v-if="q.Reset"
            >Resets {{ new Date(q.Reset).toLocaleString() }}</small
          >
          <small v-if="q.Observed"
            >Checked {{ new Date(q.Observed).toLocaleString() }}</small
          >
        </div>
        <h4 v-if="Object.keys(totals).length">Conversation totals</h4>
        <div v-for="(v, k) in totals" :key="k" class="actions">
          <b>{{
            {
              EstimatedUSD: 'Estimated cost',
              USD: 'Reported cost',
              CacheWrite: 'Cache writes',
            }[k] || k
          }}</b>
          <span>{{
            k.endsWith('USD')
              ? '$' + v.value.toFixed(4)
              : v.value.toLocaleString()
          }}</span><small>{{ v.coverage }} / {{ thread.length }} turns</small>
        </div>
        <SessionUsage v-if="job.samples" :job="job" :online="online" />
        <template v-for="(m, i) in items.usage" :key="i"
          ><h4>Turn {{ m.turn }}</h4>
          <p>{{ m.text }}</p></template
        >
      </template>
    </div>
  </aside>
</template>
<style scoped>
.comparison {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr));
  gap: 14px;
}
.comparison > div {
  min-width: 0;
}

.inspector {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--line);
  min-height: 0;
  min-width: 0;
  font-size: 13px;
  overflow-wrap: anywhere;
}
header,
nav,
.actions,
.entry {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
header,
.entry {
  justify-content: space-between;
}
header,
nav {
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
}
nav {
  flex-wrap: nowrap;
  overflow: auto;
  flex: none;
  gap: 2px;
  scrollbar-width: thin;
}
nav button {
  flex: none;
  white-space: nowrap;
}
.path {
  display: flex;
  align-items: center;
  gap: 6px;
}
.path button {
  font-size: 18px;
}
.path small {
  margin-left: auto;
}
.actions button {
  background: var(--hd-c-pressed);
  font-weight: 600;
}
.inspector small {
  font-size: 12px;
  letter-spacing: normal;
  text-transform: none;
  font-weight: 400;
}
header {
  flex: none;
}
.inspector .content {
  overscroll-behavior: contain;
}
@container (max-width:440px) {
  nav {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
  }
}
button {
  padding: 6px 8px;
  color: var(--hd-c-link);
  border: 0;
  background: transparent;
  border-radius: 8px;
  font: inherit;
  cursor: pointer;
}
button[aria-pressed='true'],
button:hover {
  background: var(--hd-c-pressed);
  color: var(--ink);
}
button:disabled {
  opacity: 0.55;
}
.content {
  overflow: auto;
  padding: 8px 12px;
  flex: 1;
  min-height: 0;
}
.entry,
details {
  border-radius: 0;
  width: 100%;
  text-align: left;
  border-bottom: 1px solid var(--line);
  padding: 10px 2px;
}
h4 {
  font-size: 14px;
  margin: 8px 0;
  line-height: 1.5;
}
small,
p {
  color: var(--muted);
}
summary {
  cursor: pointer;
}
.actions {
  padding: 6px 0;
}
pre {
  white-space: pre-wrap;
  max-height: 240px;
  overflow: auto;
}
</style>
