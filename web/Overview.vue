<script setup>
import { computed, ref } from 'vue'
import { Notify } from 'quasar'
import { defaultLayout, readLayouts } from './dashboard.js'
import OfflineSummary from './OfflineSummary.vue'
import SessionUsage from './SessionUsage.vue'
import { fleetSnapshot } from './fleet.js'
const props = defineProps({
  nodes: Object,
  connected: Boolean,
  samples: Array,
  pending: Number,
})
defineEmits(['open', 'launch', 'inbox', 'navigate'])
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
</script>
<template>
  <div class="fleet" :class="{ compact: layout.compact }">
    <small>WORKSPACE</small>
    <div class="row justify-between items-center">
      <h1>Overview</h1>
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
    <details class="layouts" :open="connected && !fleet.clients.length">
      <summary>Getting started</summary>
      <ol>
        <li>
          <b>Connect a worker</b>
          <p v-if="!connected">Waiting for the control plane to reconnect.</p>
          <p v-else-if="fleet.online">
            {{ fleet.online }} clients connected. Check installed harnesses and
            host resources in Clients.
          </p>
          <p v-else>
            Install the Synaxis client on the machine running your CLI. Use the
            client name and matching key from <code>SYNAXIS_CLIENTS</code>. Set
            <code>SYNAXIS_KEY</code> on that machine, then run the client with
            <code>-client NAME -server URL</code>. Use a server URL reachable
            from that machine.
          </p>
          <q-btn
            flat
            no-caps
            label="Check clients"
            @click="$emit('navigate', 'Clients')"
          />
        </li>
        <li>
          <b>Prepare a profile</b>
          Choose a client and harness in Profiles. Create a separate profile and
          check sign-in before launching.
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
    </details>
    <details class="layouts">
      <summary>
        Dashboard layout · {{ active || 'Default'
        }}{{ changed ? ' (modified)' : '' }}
      </summary>
      <div class="row items-center q-gutter-sm">
        <q-btn no-caps flat label="Default layout" @click="store(views, '')" />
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
        Save up to 20 layouts on this browser. Each includes the Quiet only
        filter.
      </p>
    </details>
    <div v-if="layout.metrics" class="metrics">
      <div
        v-for="[label, value] in [
          ['Live sessions', fleet.sessions.length],
          ['Needs attention', fleet.quiet],
          ['Clients online', fleet.online + ' / ' + fleet.clients.length],
          ['Session memory', fleet.memory.toLocaleString() + ' MiB'],
        ]"
        :key="label"
      >
        <span>{{ label }}</span
        ><strong>{{ connected ? value : '—' }}</strong>
      </div>
    </div>
    <div class="panels">
      <section>
        <div class="row items-center justify-between">
          <h2>Live sessions</h2>
          <q-toggle label="Quiet only" v-model="layout.quiet" dense />
        </div>
        <p v-if="!visible.length">
          {{
            !connected
              ? 'Waiting for connection…'
              : quietOnly
                ? 'No quiet alerts.'
                : 'No live sessions. Choose a client to start work.'
          }}
        </p>
        <button
          v-for="{ client, session, quiet } in visible"
          :key="JSON.stringify([client, session.ID])"
          @click="$emit('open', client, session.ID)"
        >
          <span
            ><b>{{ session.Tool }} · {{ session.Profile }}</b
            >{{ client }} · {{ session.ID.slice(-8) }}</span
          >
          <span
            >{{ session.CPU.toFixed(1) }}% CPU<br />{{
              Math.round(session.RSS / 1024)
            }}
            MiB</span
          >
          <em :class="{ quiet }">{{ quiet ? 'Quiet' : 'Running' }}</em>
        </button>
      </section>
      <section>
        <div class="row items-center justify-between">
          <h2>Inbox</h2>
          <q-btn
            no-caps
            flat
            color="primary"
            :label="pending + ' unread ›'"
            @click="$emit('inbox')"
          />
        </div>
        <template
          v-if="layout.chart && connected && fleet.online && samples.length"
        >
          <h2 class="q-mt-md">Fleet usage</h2>
          <SessionUsage
            class="fleet-chart"
            :job="{ samples, CPU: 0, RSS: 0, Status: 'running' }"
            :online="connected"
          />
        </template>
        <template v-if="layout.clients"
          ><h2>Clients</h2>
          <p v-if="!fleet.clients.length">
            Waiting for the first client to connect…
          </p>
          <button
            v-for="client in fleet.clients"
            :key="client.name"
            @click="$emit('open', client.name)"
          >
            <span
              ><b><i :class="{ up: client.online }"></i>{{ client.name }}</b
              >{{ client.tools.join(' · ') }}</span
            >
            <span
              >{{
                !connected
                  ? 'Unknown'
                  : client.online
                    ? client.live.length + ' live'
                    : 'Offline'
              }}
              ›</span
            >
          </button>
        </template>
        <OfflineSummary :fleet="fleet" :connected="connected" />
      </section>
    </div>
  </div>
</template>
<style scoped>
.layouts {
  margin: 0 0 18px;
  overflow-wrap: anywhere;
}
.layouts summary {
  cursor: pointer;
  color: var(--hd-c-link);
}
.layouts .row {
  padding-top: 14px;
}
.layouts .q-btn {
  max-width: 100%;
}
.compact .panels button:not(.q-btn) {
  padding-block: 6px;
}
.compact .metrics div {
  padding: 10px;
}
.fleet-chart {
  margin-block: 10px 24px;
}
.fleet {
  width: 94%;
  max-width: 1350px;
  margin: 32px auto;
}
.metrics,
.panels {
  display: grid;
  gap: 18px;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 20px;
}
.panels {
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  align-items: start;
}
.metrics div {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  border-radius: 14px;
  padding: 20px;
}
strong {
  display: block;
  font-size: clamp(20px, 2vw, 30px);
  margin-top: 6px;
}
h2 {
  font-size: 18px;
  font-weight: 600;
  line-height: 32px;
  letter-spacing: normal;
  margin: 0;
}
p {
  margin: 20px 0 0;
}
button:not(.q-btn) {
  display: flex;
  align-items: center;
  text-align: left;
  gap: 14px;
  width: 100%;
  border: 0;
  border-top: 1px solid var(--hd-c-divider);
  background: none;
  padding: 16px 4px;
  color: inherit;
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
button:not(.q-btn):first-of-type {
  margin-top: 16px;
}
button:not(.q-btn):hover,
button:not(.q-btn):focus-visible {
  background: var(--hd-c-pressed);
}
button:not(.q-btn) span:first-child {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
b {
  display: block;
  font-size: 15px;
  margin-bottom: 4px;
}
em {
  font: 600 12px var(--hd-font-family-base);
  color: #126347;
  background: #daf7eb;
  border-radius: 20px;
  padding: 5px 10px;
}
.quiet {
  background: #fff0d2;
  color: #834808;
}
@media (max-width: 820px) {
  .metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .panels {
    grid-template-columns: minmax(0, 1fr);
  }
  section,
  .metrics div {
    padding: 14px;
  }
  button:not(.q-btn) {
    gap: 7px;
  }
}
</style>
