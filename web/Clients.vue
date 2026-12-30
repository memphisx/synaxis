<script setup>
import { computed } from 'vue'
import { fleetSnapshot } from './fleet.js'
const props = defineProps({ nodes: Object, connected: Boolean })
defineEmits(['open'])
const fleet = computed(() => fleetSnapshot(props.nodes, props.connected))
</script>
<template>
  <div class="clients">
    <h1>Clients</h1>
    <p v-if="!fleet.clients.length">Waiting for a client to connect…</p>
    <section v-for="client in fleet.clients" :key="client.name">
      <div class="row items-center justify-between">
        <strong>{{ client.name }}</strong>
        <span
          ><i :class="{ up: client.online }"></i
          >{{
            !connected ? 'Unknown' : client.online ? 'Online' : 'Offline'
          }}</span
        >
      </div>
      <p>{{ client.tools.join(' · ') || 'No tools reported' }}</p>
      <p v-if="client.online">
        {{ client.live.length }} live sessions ·
        {{
          Math.round(client.live.reduce((sum, s) => sum + s.RSS, 0) / 1024)
        }}
        MiB
      </p>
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
.clients {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
  gap: 16px;
}
h1 {
  grid-column: 1/-1;
  margin-bottom: 0;
}
section {
  overflow-wrap: anywhere;
}
strong {
  font-size: 19px;
}
p {
  margin: 16px 0;
}
</style>
