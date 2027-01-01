<script setup>
import FleetUpdates from './FleetUpdates.vue'
import HarnessSetup from './HarnessSetup.vue'
import EmptyState from './EmptyState.vue'
import ProviderAvatar from './ProviderAvatar.vue'
import WorkspaceIcon from './WorkspaceIcon.vue'
import PairClients from './PairClients.vue'
import HostDay from './HostDay.vue'
import HostTrend from './HostTrend.vue'
import ClientCapacity from './ClientCapacity.vue'
import { computed, ref, onUnmounted } from 'vue'
import { fleetSnapshot, diagnosticSnapshot } from './fleet.js'
import { exportFile, Notify } from 'quasar'
function downloadDiagnostics(n) {
  const text = JSON.stringify(diagnosticSnapshot(n, props.connected), null, 2)
  if (exportFile('synaxis-diagnostics.json', text, 'application/json') !== true)
    Notify.create('Download unavailable.')
}
const props = defineProps({
  pair: Boolean,
  ownerToken: String,
  api: Function,
  metrics: Function,
  nodes: Object,
  connected: Boolean,
})
function capacity(value) {
  return (value / 1073741824).toFixed(1) + ' GiB'
}
function gpuLabel(gpu) {
  return (gpu.NVIDIA ? 'NVIDIA GPU ' : 'GPU ') + gpu.Card
}
function platform(os) {
  if (os === 'darwin') return 'macOS'
  if (os === 'linux') return 'Linux'
  return os
}
defineEmits(['open', 'profiles'])
const group = ref('')
const groups = computed(() =>
  [
    ...new Set(
      Object.values(props.nodes)
        .map((n) => n.Capacity?.Group)
        .filter(Boolean),
    ),
  ].sort(),
)
const now = ref(Date.now())
const ticker = setInterval(() => (now.value = Date.now()), 5000)
onUnmounted(() => clearInterval(ticker))
function maintaining(m) {
  return m && Date.parse(m.Start) <= now.value && now.value < Date.parse(m.End)
}

const archive = ref({})
const stop = new AbortController()
async function refreshArchive() {
  try {
    archive.value = await props.metrics('*', stop.signal)
  } catch {
    /* Live clients remain available. */
  }
}
refreshArchive()
const archiveTimer = setInterval(refreshArchive, 60000)
onUnmounted(() => {
  stop.abort()
  clearInterval(archiveTimer)
})
const clients = computed(() => [
  ...fleetSnapshot(props.nodes, props.connected).clients.map((client) => {
    const node = props.nodes[client.name]
    return {
      ...client,
      machine: node.Machine,
      host: node.Host,
      group: node.Capacity?.Group,
      window: node.Capacity?.Maintenance,
      seen: node.Seen,
      mode: node.LimitMode,
    }
  }),
  ...Object.keys(archive.value)
    .filter((name) => !props.nodes[name])
    .map((name) => ({ name, archived: true, online: false })),
])
const selected = ref('')
const machines = computed(() =>
  clients.value.filter(
    (c) => !groups.value.includes(group.value) || c.group === group.value,
  ),
)
const current = computed(
  () =>
    machines.value.find((c) => c.name === selected.value) ||
    machines.value.find((c) => c.online) ||
    machines.value[0],
)
</script>
<template>
  <div class="clients">
    <PairClients
      :pair="pair"
      v-if="ownerToken"
      :token="ownerToken"
      :empty="!clients.length"
      ><div>
        <small>Local workspace</small>
        <h1>Clients</h1>
      </div></PairClients
    >
    <div v-else class="page-head">
      <small>Local workspace</small>
      <h1>Clients</h1>
    </div>
    <EmptyState
      v-if="!ownerToken && !clients.length"
      title="No clients yet"
      message="An owner can pair a machine to start running sessions."
    />
    <FleetUpdates
      v-if="ownerToken"
      :api="api"
      :nodes="nodes"
      :connected="connected"
    />
    <section v-if="clients.length" class="machine-list surface">
      <div class="panel-title">
        <h2>Machines</h2>
        <span>{{ machines.filter((c) => c.online).length }} online</span>
      </div>
      <q-select
        v-if="groups.length"
        dense
        outlined
        clearable
        label="Filter by machine group"
        :options="groups"
        v-model="group"
      />
      <button
        v-for="c in machines"
        :key="c.name"
        :aria-pressed="c === current"
        @click="selected = c.name"
      >
        <WorkspaceIcon
          art="monitor"
          :color="c.online ? '#1789ba' : '#6a7c8e'"
          :size="44"
        />
        <span class="machine-name"
          ><strong>{{ c.name }}</strong
          ><span v-if="c.archived">Resource history</span
          ><span v-else
            >{{ platform(c.machine?.OS) || 'Client' }} ·
            {{ c.machine?.Arch || 'Unknown' }}</span
          ></span
        >
        <HostTrend v-if="c.online && c.host" :host="c.host" compact />
        <span
          class="state-pill"
          :title="!connected ? 'Unknown' : c.online ? 'Online' : 'Offline'"
          :class="{ idle: !c.online }"
          >{{ !connected ? 'Unknown' : c.online ? 'Online' : 'Offline' }}</span
        >
      </button>
    </section>
    <section v-if="current?.archived" class="machine-detail">
      <h2>{{ current.name }}</h2>
      <p>
        Offline · Last recorded minute
        {{ new Date(archive[current.name]).toLocaleString() }}
      </p>
      <HostDay
        :key="current.name"
        :load="metrics"
        :name="current.name"
        archived
      />
    </section>
    <section
      v-for="client in current && !current.archived ? [current] : []"
      :key="client.name"
      class="machine-detail"
    >
      <div class="panel-title">
        <h2>{{ client.name }}</h2>
        <q-btn
          dense
          flat
          no-caps
          color="primary"
          label="View sessions"
          @click="$emit('open', client.name)"
        />
      </div>
      <p
        v-if="nodes[client.name]?.HostWarnings?.length"
        role="alert"
        class="text-negative"
      >
        {{ client.online ? 'High usage' : 'Last warning' }} ·
        {{ nodes[client.name].HostWarnings.join(', ') }}
      </p>
      <p v-if="client.group">Group · {{ client.group }}</p>
      <p v-if="client.window && Date.parse(client.window.End) > now">
        {{
          maintaining(client.window)
            ? 'In maintenance'
            : 'Scheduled maintenance'
        }}
        · {{ new Date(client.window.Start).toLocaleString() }} –
        {{ new Date(client.window.End).toLocaleString() }}
      </p>
      <p v-if="client.machine">
        {{ platform(client.machine.OS) }} · {{ client.machine.Arch }} ·
        {{ client.machine.CPUs }} logical CPUs
      </p>
      <p v-else>Machine details unavailable</p>
      <div class="host" v-if="client.host">
        <small>{{
          client.online ? 'HOST RESOURCES' : 'LAST REPORTED RESOURCES'
        }}</small>
        <div v-if="client.host.Sampled" class="text-caption">
          {{ client.online ? 'Sampled' : 'Last sample' }} ·
          {{ new Date(client.host.Sampled).toLocaleString() }}
        </div>
        <div
          v-for="[label, value, total] in [
            ['CPU', client.host.CPU, 100],
            [
              'Memory',
              client.host.Memory - client.host.Available,
              client.host.Memory,
            ],
            [
              'Home disk',
              client.host.Disk - client.host.Free,
              client.host.Disk,
            ],
          ]"
          :key="label"
        >
          <template v-if="total && Number.isFinite(value)">
            <div class="row justify-between">
              <span>{{ label }}</span><span>{{
                label === 'CPU'
                  ? value.toFixed(1) + '%'
                  : capacity(value) + ' / ' + capacity(total)
              }}</span>
            </div>
            <progress :max="total" :value="value" :aria-label="label" />
          </template>
        </div>
        <div
          v-for="gpu in client.host.GPUs"
          :key="gpuLabel(gpu)"
          class="gpu-row"
        >
          <div class="row justify-between">
            <span>{{ gpuLabel(gpu) }}</span>
            <span
              ><template v-if="gpu.Total"
                >{{ (gpu.Used / 1073741824).toFixed(1) }} /
                {{ capacity(gpu.Total) }} VRAM · </template
              >{{ gpu.Busy }}%</span
            >
          </div>
          <progress
            :max="100"
            :value="gpu.Busy"
            :aria-label="gpuLabel(gpu) + ' utilization'"
          />
        </div>
        <HostTrend :host="client.host" />
      </div>
      <HostDay :load="metrics" :name="client.name" />
      <h3>
        {{ client.online ? 'Available harnesses' : 'Last reported harnesses' }}
      </h3>
      <p v-if="!client.tools.length">No harnesses reported.</p>
      <div v-for="tool in client.tools" :key="tool" class="tool">
        <ProviderAvatar :tool="tool" />
        <div>
          <b>{{ tool }} {{ client.host?.Versions?.[tool] }}</b>
          <span v-if="client.machine?.Profiles?.[tool]?.length"
            >{{ client.machine.Profiles[tool].length }}
            {{
              client.machine.Profiles[tool].length === 1
                ? 'profile'
                : 'profiles'
            }}</span
          >
        </div>
        <q-btn
          no-caps
          label="Launch"
          :disable="
            !client.online ||
            maintaining(client.window) ||
            nodes[client.name].Capacity?.Drain
          "
          @click="
            $emit('open', client.name, null, { tool, profile: 'default' })
          "
        />
      </div>
      <div class="account-note">
        {{
          client.tools.includes('Shell')
            ? 'Shell enabled'
            : 'Shell access disabled'
        }}
        <q-btn
          dense
          no-caps
          flat
          color="primary"
          label="Manage profiles"
          @click="$emit('profiles', client.name)"
        />
      </div>
      <template v-if="client.live.length">
        <small>LIVE SESSIONS</small>
        <button
          class="live"
          v-for="s in client.live"
          :key="s.ID"
          @click="$emit('open', client.name, s.ID)"
        >
          <span
            ><b>{{ nodes[client.name].Labels?.[s.ID]?.Title || s.Tool }}</b
            >{{ s.Profile }} · {{ s.ID.slice(-6) }}</span
          >
          <span
            >{{ s.CPU.toFixed(1) }}% CPU · {{ Math.round(s.RSS / 1024) }} MiB
            ›</span
          >
        </button>
      </template>
      <div class="usage" v-if="client.online">
        <span
          >Live sessions<b>{{ client.live.length }}</b></span
        >
        <span
          >Session CPU<b>{{ client.usage.cpu.toFixed(1) }}%</b></span
        >
        <span
          >Session RAM<b>{{ client.usage.memory }} MiB</b></span
        >
      </div>
      <p v-else-if="client.seen">
        Last report · {{ new Date(client.seen).toLocaleString() }}
      </p>
      <HarnessSetup
        :node="nodes[client.name]"
        :api="api"
        v-if="ownerToken"
        :key="client.name"
        :client="client"
      />
      <details>
        <summary>Client capabilities</summary>
        <q-btn
          flat
          dense
          no-caps
          label="Download diagnostics"
          @click="downloadDiagnostics(nodes[client.name])"
        />
        <p>
          Includes builds, platform, resources and provider versions. Omits
          client names, profiles, directories and session content.
        </p>
        <p>
          Client build ·
          {{ nodes[client.name].ClientBuild?.slice(0, 12) || 'Unknown'
          }}<br />Connected replica ·
          {{ nodes[client.name].ServerBuild?.slice(0, 12) || 'Unknown' }}
        </p>
        <p
          v-if="
            nodes[client.name].ClientBuild &&
            nodes[client.name].ServerBuild &&
            nodes[client.name].ClientBuild !== nodes[client.name].ServerBuild
          "
        >
          Different builds. Check reported capabilities before assigning work.
        </p>
        <div class="table-wrap">
          <table>
            <caption>
              Harness capabilities
            </caption>
            <thead>
              <tr>
                <th>Provider</th>
                <th>Installed</th>
                <th>Tasks</th>
                <th>Structured chat</th>
                <th>Sign-in check</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="tool in [
                  'Codex',
                  'Claude Code',
                  'Hermes',
                  ...(client.tools.includes('Synaxis') ? ['Synaxis'] : []),
                ]"
                :key="tool"
              >
                <th scope="row">{{ tool }}</th>
                <td>
                  {{
                    client.tools.includes(tool)
                      ? client.host?.Versions?.[tool] || 'Detected'
                      : 'Unavailable'
                  }}
                </td>
                <td>
                  {{
                    nodes[client.name].TaskTools?.includes(tool) ? 'Yes' : '—'
                  }}
                </td>
                <td>
                  {{
                    client.tools.includes(tool) &&
                    nodes[client.name].TaskTools?.includes(tool) &&
                    nodes[client.name].CanRunOnce &&
                    (tool !== 'Hermes' || nodes[client.name].HermesStream)
                      ? 'Yes'
                      : '—'
                  }}
                </td>
                <td>
                  {{
                    client.tools.includes(tool) &&
                    nodes[client.name].CanCheckProfile &&
                    tool !== 'Synaxis' &&
                    tool !== 'Hermes'
                      ? 'Yes'
                      : '—'
                  }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <dl class="features">
          <template
            v-for="[feature, enabled] in [
              ['Workspace browsing', nodes[client.name].CanBrowse],
              ['Git handovers', nodes[client.name].CanHandoff],
              ['Profile management', nodes[client.name].CanEditProfiles],
              ['Graceful stop and timeouts', nodes[client.name].CanTimeRuns],
              ['Live limit adjustments', nodes[client.name].CanAdjust],
              ['Conversation recovery', nodes[client.name].Recovery],
              ['Session scheduling', nodes[client.name].TaskTools?.length],
              ['Shell access', client.tools.includes('Shell')],
            ]"
            :key="feature"
          >
            <dt>{{ feature }}</dt>
            <dd>{{ enabled ? 'Enabled' : 'Unavailable' }}</dd>
          </template>
        </dl>
        <p>
          Task harnesses ·
          {{ nodes[client.name].TaskTools?.join(', ') || 'None' }}
        </p>
      </details>
      <ClientCapacity
        v-if="client.online && nodes[client.name].Capacity"
        :node="nodes[client.name]"
        :online="client.online"
        :api="api"
        :running="client.live.length"
      />
      <p>
        Limits ·
        {{
          client.mode === 'cgroup'
            ? 'Kernel enforced'
            : client.mode === 'watchdog'
              ? 'Stop thresholds'
              : 'Unavailable'
        }}
      </p>
    </section>
  </div>
</template>
<style scoped>
.table-wrap {
  overflow: auto;
}
table {
  width: 100%;
  text-align: left;
  border-collapse: collapse;
  font-size: 13px;
}
caption {
  font-weight: bold;
  text-align: left;
}
th,
td {
  padding: 6px;
  border-bottom: 1px solid var(--hd-c-divider);
}

summary {
  cursor: pointer;
  color: var(--hd-c-link);
  font-weight: 600;
}
.features {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 6px;
}
.features dd {
  margin: 0;
}

.host {
  margin: 16px 0;
}
progress {
  display: block;
  width: 100%;
  height: 9px;
  margin: 5px 0 10px;
  accent-color: var(--hd-c-link);
}
.clients {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: minmax(255px, 1fr) minmax(0, 2fr);
  gap: 12px;
  align-items: start;
}
h1 {
  grid-column: 1/-1;
  margin-bottom: 0;
}
section {
  overflow-wrap: anywhere;
}
strong {
  font-size: 20px;
}
p {
  margin: 10px 0 18px;
}
small {
  display: block;
  margin: 24px 0 10px;
}
.usage {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  background: var(--canvas);
  border-radius: 12px;
  padding: 12px;
}
span {
  font-size: 13px;
}
b {
  display: block;
}
.usage b {
  font-size: 17px;
  margin-top: 6px;
}
.tool,
.live {
  padding: 8px 0;
  border-top: 1px solid var(--hd-c-divider);
}
.live {
  overflow-wrap: anywhere;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  background: none;
  border: none;
  border-top: 1px solid var(--hd-c-divider);
  width: 100%;
  text-align: left;
  font: inherit;
  color: inherit;
  cursor: pointer;
}
.live:hover {
  color: var(--hd-c-link);
}
.page-head {
  grid-column: 1/-1;
}
.page-head small,
.pairing-region small {
  margin: 0 0 4px;
}
.machine-list {
  container-type: inline-size;
  padding: 0;
  overflow: hidden;
}
.machine-list .q-select {
  margin: 14px;
}
.machine-list button {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 11px 14px;
  background: transparent;
  color: inherit;
  width: 100%;
  border: none;
  border-bottom: 1px solid var(--line);
  text-align: left;
  font: inherit;
  cursor: pointer;
}
.machine-list button:last-child {
  border: 0;
}
.machine-list button:hover,
.machine-list button[aria-pressed='true'] {
  background: var(--tint);
}
.machine-list button[aria-pressed='true'] {
  box-shadow: inset 4px 0 #2399ed;
}
.machine-list .machine-name {
  min-width: 0;
  flex: 1;
}
.machine-list .machine-name > * {
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
@container (max-width:435px) {
  .machine-list button .state-pill:not(.idle) {
    font-size: 0;
    gap: 0;
    padding: 3px;
    color: transparent;
  }
  .machine-list button .machine-name > span {
    font-size: 12px;
  }
  .machine-list button:has(.mini-trends) {
    gap: 8px;
  }
}
.machine-name strong {
  display: block;
  font-size: 16px;
}
.machine-name span,
.panel-title span,
.tool div span {
  color: var(--muted);
}
.machine-detail > .panel-title {
  margin: -24px -24px 18px;
}
.machine-detail h3 {
  margin: 18px 0;
}
.machine-detail > .usage {
  margin: 16px 0;
}
.machine-detail .tool,
.account-note {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
}
.tool > div {
  flex: 1;
}
.account-note {
  flex-wrap: wrap;
  background: var(--tint);
  border-radius: 12px;
  font-size: 14px;
  padding: 10px 16px;
  margin-top: 10px;
}
progress {
  appearance: none;
  border: none;
  border-radius: 4px;
  background: var(--canvas);
  overflow: hidden;
  height: 7px;
}
progress::-webkit-progress-bar {
  background: var(--canvas);
}
progress::-webkit-progress-value {
  background: #178fe0;
}
@media (max-width: 1100px) {
  .clients {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (max-width: 600px) {
  .machine-detail > .panel-title {
    margin: -16px -16px 14px;
  }
  .machine-list button {
    padding: 15px 12px;
    gap: 10px;
  }
}
@media (max-width: 520px) {
  section {
    padding: 12px;
  }
  .usage {
    padding: 10px;
  }
  .usage b {
    font-size: 15px;
  }
}
</style>
