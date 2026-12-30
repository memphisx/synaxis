<script setup>
import HostTrend from './HostTrend.vue'
import ClientCapacity from './ClientCapacity.vue'
import { computed } from 'vue'
import { fleetSnapshot } from './fleet.js'
const props = defineProps({ api: Function, nodes: Object, connected: Boolean })
function capacity(value) {
  return (value / 1073741824).toFixed(1) + ' GiB'
}
function platform(os) {
  if (os === 'darwin') return 'macOS'
  if (os === 'linux') return 'Linux'
  return os
}
defineEmits(['open'])
const clients = computed(() =>
  fleetSnapshot(props.nodes, props.connected).clients.map((client) => {
    const node = props.nodes[client.name]
    return {
      ...client,
      machine: node.Machine,
      host: node.Host,
      seen: node.Seen,
      mode: node.LimitMode,
    }
  }),
)
</script>
<template>
  <div class="clients">
    <h1>Clients</h1>
    <p v-if="!clients.length">Waiting for a client to connect…</p>
    <section v-for="client in clients" :key="client.name">
      <div class="row items-center justify-between">
        <strong>{{ client.name }}</strong>
        <span
          ><i :class="{ up: client.online }"></i
          >{{
            !connected ? 'Unknown' : client.online ? 'Online' : 'Offline'
          }}</span
        >
      </div>
      <p v-if="client.machine">
        {{ platform(client.machine.OS) }} · {{ client.machine.Arch }} ·
        {{ client.machine.CPUs }} logical CPUs
      </p>
      <p v-else>Machine details unavailable</p>
      <div class="host" v-if="client.online && client.host">
        <small>HOST RESOURCES</small>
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
              <span>{{ label }}</span
              ><span>{{
                label === 'CPU'
                  ? value.toFixed(1) + '%'
                  : capacity(value) + ' / ' + capacity(total)
              }}</span>
            </div>
            <progress :max="total" :value="value" :aria-label="label" />
          </template>
        </div>
        <HostTrend :host="client.host" />
      </div>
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
      <template v-if="client.live.length">
        <small>LIVE SESSIONS</small>
        <button
          class="live"
          v-for="s in client.live"
          :key="s.ID"
          @click="$emit('open', client.name, s.ID)"
        >
          <span
            ><b>{{ s.Tool }} · {{ s.Profile }}</b
            >{{ s.ID.slice(-8) }}</span
          >
          <span
            >{{ s.CPU.toFixed(1) }}% CPU · {{ Math.round(s.RSS / 1024) }} MiB
            ›</span
          >
        </button>
      </template>
      <small>{{
        client.online ? 'AVAILABLE TOOLS' : 'LAST REPORTED TOOLS'
      }}</small>
      <p v-if="!client.tools.length">No tools reported.</p>
      <div v-for="tool in client.tools" :key="tool" class="tool">
        <div class="row items-center justify-between">
          <b>{{ tool }} {{ client.host?.Versions?.[tool] }}</b>
          <q-btn
            flat
            dense
            no-caps
            color="primary"
            label="New session"
            :disable="!client.online || nodes[client.name].Capacity?.Drain"
            @click="
              $emit('open', client.name, null, { tool, profile: 'default' })
            "
          />
        </div>
        <p
          v-if="client.host?.Options?.[tool]?.Efforts?.length"
          class="text-caption"
        >
          Reasoning effort · {{ client.host.Options[tool].Efforts.join(' · ') }}
        </p>
        <template v-if="client.machine?.Profiles?.[tool]">
          <div v-if="client.machine.Profiles[tool].length" class="profiles">
            <span>Use profile</span>
            <q-btn
              v-for="profile in client.machine.Profiles[tool]"
              :key="profile"
              dense
              no-caps
              outline
              rounded
              color="primary"
              :label="profile"
              :disable="!client.online || nodes[client.name].Capacity?.Drain"
              @click="$emit('open', client.name, null, { tool, profile })"
            />
          </div>
          <span v-else>No profiles yet</span>
        </template>
        <span v-else>Profiles unavailable</span>
      </div>
      <q-btn
        outline
        no-caps
        color="primary"
        label="Open client"
        @click="$emit('open', client.name)"
      />
    </section>
  </div>
</template>
<style scoped>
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
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr));
  gap: 18px;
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
  background: var(--hd-c-bg);
  border-radius: 12px;
  padding: 16px;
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
  padding: 12px 0;
  border-top: 1px solid var(--hd-c-divider);
}
.live {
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
.profiles {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 6px;
}
.profiles .q-btn {
  max-width: 100%;
  font-size: 13px;
  padding: 4px 12px;
}
.tool:last-of-type {
  margin-bottom: 14px;
}
@media (max-width: 520px) {
  section {
    padding: 16px;
  }
  .usage {
    padding: 10px;
  }
  .usage b {
    font-size: 15px;
  }
}
</style>
