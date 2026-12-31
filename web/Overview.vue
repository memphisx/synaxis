<script setup>
import EmptyState from './EmptyState.vue'
import RunVitals from './RunVitals.vue'
import ProviderAvatar from './ProviderAvatar.vue'
import { computed, ref } from 'vue'
import { Notify } from 'quasar'
import { defaultLayout, readLayouts } from './dashboard.js'
import OfflineSummary from './OfflineSummary.vue'
import { chart } from './resources.js'
import { fleetSnapshot } from './fleet.js'
const props = defineProps({
  owner: Boolean,
  nodes: Object,
  captions: Object,
  connected: Boolean,
  samples: Array,
  pending: Number,
  items: Array,
})
defineEmits(['prepare-codex', 'open', 'launch', 'inbox', 'navigate'])
const fleet = computed(() => fleetSnapshot(props.nodes, props.connected))
const storage = 'synaxis.dashboards'
let saved
try {
  saved = localStorage.getItem(storage)
} catch {}
const initial = readLayouts(saved)
const views = ref(initial.views)
const active = ref(initial.active)
const title = ref(initial.active)
const layout = ref({ ...defaultLayout })
function apply(name) {
  const view = views.value.find((v) => v.name === name) || defaultLayout
  for (const k of Object.keys(defaultLayout)) layout.value[k] = view[k]
  active.value = title.value = name
}
apply(initial.active)
function store(list, name) {
  try {
    localStorage.setItem(storage, JSON.stringify({ views: list, active: name }))
  } catch {
    Notify.create('Browser storage unavailable. Changes were not saved.')
    return
  }
  views.value = list
  apply(name)
}
const existing = computed(() =>
  views.value.some((v) => v.name === title.value.trim()),
)
function save() {
  const name = title.value.trim()
  if (
    !name ||
    name.length > 48 ||
    (!existing.value && views.value.length >= 20)
  )
    return
  store(
    [...views.value.filter((v) => v.name !== name), { name, ...layout.value }],
    name,
  )
}
const changed = computed(() => {
  const original =
    views.value.find((v) => v.name === active.value) || defaultLayout
  return Object.keys(defaultLayout).some((k) => layout.value[k] !== original[k])
})
const visible = computed(() =>
  fleet.value.sessions.filter((s) => !layout.value.quiet || s.quiet),
)
const loaded = computed(() =>
  fleet.value.clients.flatMap((c) =>
    c.online
      ? (props.nodes[c.name].LoadedCodex?.Threads || []).map((row) => ({
          ...row,
          client: c.name,
        }))
      : [],
  ),
)
const stats = computed(() => [
  ['Live sessions', fleet.value.sessions.length, 'cpu'],
  ['Inbox', props.pending, 'inbox'],
  [
    'Clients online',
    fleet.value.online + ' / ' + fleet.value.clients.length,
    'clients',
  ],
  [
    'Session memory',
    fleet.value.memory > 1024
      ? (fleet.value.memory / 1024).toFixed(1) + ' GiB'
      : fleet.value.memory + ' MiB',
    'memory',
  ],
])
const titles = {
  input: 'Input needed',
  approval: 'Approval',
  active: 'Working',
  idle: 'Idle',
  systemError: 'Error',
  loaded: 'Loaded',
}
function spark(samples, key) {
  return chart(samples || [], key).path
}
</script>
<template>
  <div class="fleet" :class="{ compact: layout.compact }">
    <EmptyState
      v-if="connected && !fleet.clients.length && !items.length"
      title="No clients yet"
      message="Connect a machine to start and monitor sessions."
      :action="owner ? 'Pair your first client' : ''"
      @create="$emit('navigate', 'Pair')"
    />
    <template v-else
      ><div class="row justify-between items-center heading">
        <div>
          <small>Local workspace</small>
          <h1>Overview</h1>
        </div>
        <q-btn
          color="primary"
          no-caps
          label="+ New session"
          @click="$emit('launch')"
        />
      </div>
      <p v-if="!connected" role="status">
        Reconnecting… Live metrics are unavailable.
      </p>

      <div v-if="layout.metrics" class="metrics surface">
        <div v-for="[label, value, key] in stats" :key="key">
          <span>{{ label }}</span>
          <div class="metric-bottom">
            <strong>{{ connected ? value : '—' }}</strong>
            <svg
              v-if="
                layout.chart &&
                connected &&
                samples.length > 1 &&
                ['cpu', 'memory'].includes(key)
              "
              viewBox="0 0 260 54"
              preserveAspectRatio="none"
              width="100"
              height="28"
              :aria-label="
                key === 'cpu'
                  ? 'Fleet CPU over two minutes'
                  : 'Fleet memory over two minutes'
              "
            >
              <path
                :d="spark(samples, key)"
                fill="none"
                :stroke="key === 'cpu' ? '#349afa' : '#19ae8a'"
                stroke-width="1.8"
                vector-effect="non-scaling-stroke"
              />
            </svg>
            <span v-if="key === 'clients'" class="bars"
              ><i
                v-for="c in fleet.clients.slice(0, 8)"
                :key="c.name"
                :class="{ up: c.online }"
              ></i
            ></span>
            <svg
              v-if="key === 'inbox'"
              viewBox="0 0 24 24"
              width="25"
              height="25"
              stroke="#d87d14"
              fill="none"
              stroke-width="1.8"
            >
              <path d="M3 13 7 4h10l4 9v6H3zM3 13h5l2 3h4l2-3h5" />
            </svg>
          </div>
        </div>
      </div>
      <div class="panels">
        <div class="stack">
          <section class="surface">
            <div class="panel-title">
              <h2>Live sessions</h2>
              <span class="legend" v-if="layout.chart && visible.length"
                >CPU · 2 min</span
              ><q-toggle
                v-if="fleet.sessions.length"
                label="Quiet only"
                v-model="layout.quiet"
                dense
              />
            </div>
            <p v-if="!visible.length">
              {{
                !connected
                  ? 'Waiting for connection…'
                  : layout.quiet
                    ? 'No quiet alerts.'
                    : loaded.length
                      ? 'No Synaxis sessions running. Open a Codex conversation below.'
                      : 'No live sessions. Choose a client to start work.'
              }}
            </p>
            <button
              class="sessionrow"
              v-for="{ client, session, quiet } in visible"
              :key="client + session.ID"
              @click="$emit('open', client, session.ID)"
            >
              <ProviderAvatar :tool="session.Tool" />
              <span class="rowtext"
                ><b>{{
                  nodes[client].Labels?.[session.ID]?.Title ||
                  session.Tool + ' · ' + session.Profile
                }}</b
                >{{ session.Tool }} · {{ client }} · {{ session.Profile }}</span
              >
              <em
                class="state-pill"
                :class="{ wait: quiet || session.Permission }"
                >{{
                  session.Permission
                    ? 'Needs input'
                    : quiet
                      ? nodes[client]?.Activity?.[session.ID]?.PossibleInput
                        ? 'Check input'
                        : 'Quiet'
                      : 'Running'
                }}</em
              >
              <svg
                v-if="layout.chart && session.samples?.length > 1"
                class="spark"
                viewBox="0 0 260 54"
                preserveAspectRatio="none"
                :aria-label="session.CPU.toFixed(1) + '% CPU'"
              >
                <path
                  :d="spark(session.samples, 'cpu')"
                  fill="none"
                  stroke="#339bf2"
                  stroke-width="1.7"
                  vector-effect="non-scaling-stroke"
                />
              </svg>
              <RunVitals
                :cpu="session.CPU"
                :memory="session.RSS / 1024"
                :terminal-only="!!session.CodexThread"
              />
              <span class="chevron" aria-hidden="true">›</span>
            </button>
          </section>
          <section class="surface" v-if="loaded.length && !layout.quiet">
            <div class="panel-title">
              <h2>Loaded in Codex</h2>
              <span>{{ loaded.length }} conversations</span>
            </div>
            <button
              class="sessionrow"
              v-for="r in loaded.slice(0, 5)"
              :key="r.ID + r.client + r.Profile"
              @click="$emit('prepare-codex', r)"
            >
              <ProviderAvatar tool="Codex" /><span class="rowtext"
                ><b>{{
                  captions?.[r.client]?.[r.Profile + '/' + r.ID]?.Title ||
                  captions?.[r.client]?.[r.Profile + '/' + r.ID]?.Folder ||
                  'Codex conversation'
                }}</b
                >{{ r.client }} · {{ r.Profile }}</span
              ><em
                class="state-pill"
                :class="{
                  idle: r.State === 'idle',
                  wait: ['approval', 'input', 'systemError'].includes(r.State),
                }"
                >{{ titles[r.State] || 'Loaded' }}</em
              ><span class="chevron">›</span>
            </button>
          </section>
        </div>
        <div class="stack">
          <section class="surface">
            <div class="panel-title">
              <h2>
                Inbox <em v-if="pending">{{ pending }}</em>
              </h2>
              <button @click="$emit('inbox')">Open →</button>
            </div>
            <p v-if="!items?.length">No recent messages.</p>
            <button
              class="inbox-row"
              v-for="entry in items?.slice(0, 4)"
              :key="entry.key"
              @click="$emit('inbox', entry.key)"
            >
              <span
                ><small>{{ entry.kind }}</small
                >{{
                  new Date(entry.updated).toLocaleTimeString([], {
                    hour: '2-digit',
                    minute: '2-digit',
                  })
                }}</span
              >
              <b>{{
                entry.task?.Description ||
                entry.session?.Tool + ' · ' + entry.session?.Profile
              }}</b
              >{{ entry.task?.From || entry.client || 'Operator'
              }}{{ entry.task?.To ? ' → ' + entry.task.To : '' }}
            </button>
          </section>
          <section class="surface quiet-note" v-if="fleet.quiet">
            <div class="panel-title">
              <h2>Quiet session</h2>
              <i></i>
            </div>
            <p>
              {{ fleet.sessions[0].session.Tool }} on
              {{ fleet.sessions[0].client }} has stopped producing output. It
              may still be working.
            </p>
            <q-btn
              no-caps
              label="Inspect session"
              @click="
                $emit(
                  'open',
                  fleet.sessions[0].client,
                  fleet.sessions[0].session.ID,
                )
              "
            />
          </section>
          <section class="surface" v-if="layout.clients">
            <div class="panel-title">
              <h2>Clients</h2>
              <button @click="$emit('navigate', 'Clients')">
                Manage clients →
              </button>
            </div>
            <p v-if="!fleet.clients.length">
              Waiting for the first client to connect…
            </p>
            <div class="machines" v-else>
              <button
                v-for="c in fleet.clients"
                :key="c.name"
                @click="$emit('open', c.name)"
              >
                <b><i :class="{ up: c.online }"></i>{{ c.name }}</b
                >{{
                  !connected
                    ? 'Unknown'
                    : !c.online
                      ? 'Offline'
                      : Number.isFinite(nodes[c.name].Host?.CPU)
                        ? nodes[c.name].Host.CPU.toFixed(0) + '% CPU'
                        : c.live.length + ' live'
                }}
              </button>
            </div>
          </section>
          <details class="layouts" :open="connected && !fleet.clients.length">
            <summary>Getting started</summary>
            <ol>
              <li>
                <b>Connect a worker</b>
                <p v-if="!connected">
                  Waiting for the control plane to reconnect.
                </p>
                <p v-else-if="fleet.online">
                  {{ fleet.online }} clients connected. Check installed
                  harnesses and host resources in Clients.
                </p>
                <p v-else>
                  Open Clients and copy the pairing command. Run it on the
                  machine with Synaxis and your harnesses installed. The owner
                  can approve the request after comparing the code with the
                  terminal.
                </p>
                <q-btn
                  flat
                  no-caps
                  :label="
                    fleet.online ? 'Check clients' : 'Pair your first client'
                  "
                  @click="$emit('navigate', fleet.online ? 'Clients' : 'Pair')"
                />
              </li>
              <li>
                <b>Prepare a profile</b>
                Choose a client and harness in Profiles. Create a separate
                profile and check sign-in before launching.
                <q-btn
                  flat
                  no-caps
                  label="Open profiles"
                  :disable="!fleet.online"
                  @click="$emit('navigate', 'Profiles')"
                />
              </li>
              <li>
                <b>Run your first session</b>
                Select New session, choose a workspace and confirm your resource
                limits. Switch between Chat and Terminal as you work.
              </li>
            </ol>
            <OfflineSummary :fleet="fleet" :connected="connected" />
          </details>
          <details class="layouts">
            <summary>
              Dashboard layout · {{ active || 'Default'
              }}{{ changed ? ' (modified)' : '' }}
            </summary>
            <div class="row items-center q-gutter-sm">
              <q-btn
                no-caps
                flat
                label="Default layout"
                @click="store(views, '')"
              />
              <q-btn
                v-for="view in views"
                :key="view.name"
                outline
                no-caps
                :aria-pressed="active === view.name"
                :label="view.name"
                @click="store(views, view.name)"
              />
            </div>
            <div class="row items-center q-gutter-md">
              <q-toggle
                v-for="[key, label] in [
                  ['metrics', 'Metrics'],
                  ['chart', 'Usage chart'],
                  ['clients', 'Client list'],
                  ['compact', 'Compact rows'],
                ]"
                :key="key"
                v-model="layout[key]"
                :label="label"
                dense
              />
            </div>
            <div class="row items-center q-gutter-sm">
              <q-input
                outlined
                dense
                label="Layout name"
                maxlength="48"
                v-model="title"
              />
              <q-btn
                no-caps
                color="primary"
                :disable="!title.trim() || (!existing && views.length >= 20)"
                :label="existing ? 'Update layout' : 'Save layout'"
                @click="save"
              />
              <q-btn
                v-if="active"
                no-caps
                flat
                label="Delete selected layout"
                @click="
                  store(
                    views.filter((v) => v.name !== active),
                    '',
                  )
                "
              />
            </div>
            <p>
              Save up to 20 layouts on this browser. Each includes the Quiet
              only filter.
            </p>
          </details>
        </div>
      </div></template
    >
  </div>
</template>
<style scoped>
.fleet {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.heading small {
  display: block;
  margin-bottom: 4px;
}
.metrics,
.panels,
.stack,
.machines {
  display: grid;
  min-width: 0;
}
.metrics {
  grid-template-columns: repeat(4, minmax(0, 1fr));
  padding: 12px 0;
}
.metrics > div {
  padding: 0 22px;
  min-width: 0;
  color: var(--muted);
  font-size: 14px;
  font-weight: 600;
}
.metrics > div + div {
  border-left: 1px solid var(--line);
}
.metric-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 5px;
}
.metric-bottom strong {
  font-size: clamp(21px, 2vw, 32px);
  letter-spacing: -0.8px;
  color: var(--ink);
  line-height: 1.25;
  white-space: nowrap;
}
.metric-bottom svg {
  min-width: 0;
}
.bars {
  display: flex;
  gap: 4px;
  overflow: hidden;
}
.bars i {
  width: 13px;
  margin: 0;
  height: 21px;
  border-radius: 4px;
  background: var(--line);
}
i.up {
  background: #18aa82;
}
.panels {
  grid-template-columns: minmax(0, 1.88fr) minmax(290px, 1fr);
  align-items: start;
  gap: 12px;
}
.stack {
  gap: 12px;
}
section.surface {
  padding: 0;
  overflow: hidden;
}
.panel-title,
.legend,
.layouts {
  font-size: 13px;
  color: var(--muted);
}
.legend {
  margin-left: auto;
}
.panel-title h2 {
  color: var(--ink);
}
.panel-title em {
  display: inline-grid;
  place-items: center;
  border-radius: 16px;
  background: #cf6107;
  color: white;
  font: 600 12px/21px var(--hd-font-family-base);
  min-width: 21px;
  padding-inline: 5px;
  vertical-align: middle;
}
.panel-title button,
.sessionrow,
.machines button,
.inbox-row {
  color: inherit;
  appearance: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
  border: 0;
  background: transparent;
  padding: 0;
}
.panel-title button,
.layouts summary {
  font-weight: 600;
  color: var(--link);
  cursor: pointer;
}
.sessionrow:hover,
.machines button:hover,
.inbox-row:hover {
  background: var(--tint);
}
.sessionrow,
.inbox-row {
  width: 100%;
  padding: 9px 14px;
  color: var(--muted);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.sessionrow + .sessionrow,
.inbox-row + .inbox-row {
  border-top: 1px solid var(--line);
}
.sessionrow > .run-vitals {
  display: grid;
  gap: 0;
  text-align: right;
  min-width: 94px;
}
.sessionrow {
  display: flex;
  align-items: center;
  gap: 10px;
}
.rowtext {
  min-width: 0;
  flex: 1;
}
b {
  display: block;
  color: var(--ink);
  font-size: 15px;
  margin-bottom: 4px;
}
.spark {
  width: clamp(50px, 7vw, 105px);
  height: 28px;
}
.chevron {
  font-size: 24px;
  color: var(--muted);
}
.cpu {
  font-variant-numeric: tabular-nums;
}
.inbox-row > span {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  align-items: center;
  margin-bottom: 4px;
}
.inbox-row b {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.inbox-row:first-of-type small {
  color: var(--warning-ink, #935005);
}
.machines {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 8px;
}
.machines button {
  text-align: center;
  font-size: 13px;
  color: var(--muted);
  padding: 8px;
  overflow-wrap: anywhere;
}
.machines button:nth-child(n + 3) {
  border-top: 1px solid var(--line);
}
.machines button:nth-child(even) {
  border-left: 1px solid var(--line);
}
.machines i {
  vertical-align: middle;
}
.surface p {
  margin: 0;
  padding: 18px 22px;
  color: var(--muted);
}
.quiet-note i {
  background: #e78e15;
}
.quiet-note .q-btn {
  margin: 0 22px 20px;
}
.layouts {
  overflow-wrap: anywhere;
  padding: 0 4px;
}
.layouts[open] {
  padding: 18px;
  background: var(--hd-c-surface);
  border-radius: 14px;
  border: 1px solid var(--line);
}
.layouts summary {
  color: var(--muted);
}
.layouts .row {
  padding-top: 14px;
}
.layouts .q-btn {
  max-width: 100%;
}
.compact .sessionrow {
  padding-block: 7px;
}
.compact .metrics {
  padding-block: 10px;
}
@media (max-width: 1120px) {
  .spark,
  .legend {
    display: none;
  }
  .metrics > div {
    padding: 0 14px;
  }
}
@media (max-width: 690px), (min-width: 961px) and (max-width: 1090px) {
  .sessionrow:has(.run-vitals) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    row-gap: 2px;
  }
  .sessionrow > .run-vitals {
    grid-column: 2/-1;
    display: flex;
    gap: 10px;
    text-align: left;
  }
  .sessionrow .chevron {
    display: none;
  }
}
@media (max-width: 820px) {
  .fleet,
  .panels,
  .stack {
    gap: 10px;
  }
  .panels {
    grid-template-columns: minmax(0, 1fr);
  }
  .metrics {
    grid-template-columns: 1fr 1fr;
    row-gap: 16px;
    padding: 14px 0;
  }
  .metrics > div:nth-child(3) {
    border: 0;
  }
  .metric-bottom svg {
    max-width: 40%;
  }
  .sessionrow,
  .inbox-row {
    padding: 8px 10px;
    gap: 9px;
  }
  .machines button:nth-child(odd) {
    border-left: none;
  }
  .chevron {
    display: none;
  }
}
</style>
