<script setup>
import { computed, ref } from 'vue'
import SessionUsage from './SessionUsage.vue'
import { fleetSnapshot } from './fleet.js'
const props = defineProps({
  nodes: Object,
  connected: Boolean,
  samples: Array,
  pending: Number,
})
defineEmits(['open', 'launch', 'inbox'])
const fleet = computed(() => fleetSnapshot(props.nodes, props.connected))
const quietOnly = ref(false)
const visible = computed(() =>
  fleet.value.sessions.filter((s) => !quietOnly.value || s.quiet),
)
</script>
<template>
  <div class="fleet">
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
    <div class="metrics">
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
          <q-toggle label="Quiet only" v-model="quietOnly" dense />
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
        <template v-if="connected && fleet.online && samples.length">
          <h2 class="q-mt-md">Fleet usage</h2>
          <SessionUsage
            class="fleet-chart"
            :job="{ samples, CPU: 0, RSS: 0, Status: 'running' }"
            :online="connected"
          />
        </template>
        <h2>Clients</h2>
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
      </section>
    </div>
  </div>
</template>
<style scoped>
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
