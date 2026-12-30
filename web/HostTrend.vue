<script setup>
import { ref, watch } from 'vue'
const props = defineProps({ host: Object })
const samples = ref([])
const rate = (v) =>
  v >= 1048576
    ? (v / 1048576).toFixed(1) + ' MiB/s'
    : (v / 1024).toFixed(1) + ' KiB/s'
const time = (t) => new Date(t).toLocaleTimeString()
watch(
  () => props.host.Sampled,
  (stamp) => {
    const h = props.host
    if (!stamp || !Number.isFinite(Date.parse(stamp))) return
    const cpu = Number.isFinite(h.CPU) ? h.CPU : null
    const ram = h.Memory ? 100 * (1 - h.Available / h.Memory) : null
    samples.value = [...samples.value.slice(-59), { stamp, cpu, ram }]
  },
  { immediate: true },
)
</script>
<template>
  <div v-if="host.Network" class="row justify-between">
    <span>Network</span
    ><span
      >↓ {{ rate(host.Network.Receive) }} · ↑
      {{ rate(host.Network.Send) }}</span
    >
  </div>
  <details v-if="samples.length">
    <summary>Recent host usage · {{ samples.length }} samples</summary>
    <p>
      Up to 60 samples while this page is open. Times use this browser’s clock
      zone.
    </p>
    <div v-for="metric in ['cpu', 'ram']" :key="metric">
      <b>{{ metric.toUpperCase() }}</b>
      <div class="bars" aria-hidden="true">
        <i
          v-for="s in samples"
          :key="s.stamp"
          :style="{
            height: s[metric] == null ? '0' : Math.max(1, s[metric]) + '%',
          }"
          :title="time(s.stamp) + ' · ' + (s[metric]?.toFixed(1) ?? '—') + '%'"
        />
      </div>
    </div>
    <details>
      <summary>Sample values</summary>
      <div class="values">
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>CPU %</th>
              <th>RAM %</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in samples.slice().reverse()" :key="s.stamp">
              <td>{{ time(s.stamp) }}</td>
              <td>{{ s.cpu?.toFixed(1) ?? '—' }}</td>
              <td>{{ s.ram?.toFixed(1) ?? '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </details>
  </details>
</template>
<style scoped>
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  margin: 8px 0;
}
.bars {
  display: grid;
  grid-template-columns: repeat(60, 1fr);
  gap: 1px;
  align-items: end;
  height: 50px;
  background: var(--hd-c-bg);
  border-bottom: 1px solid var(--hd-c-divider);
  margin-bottom: 8px;
}
.bars i {
  background: var(--hd-c-link);
}
.values {
  max-height: 180px;
  overflow: auto;
}
table {
  width: 100%;
  text-align: left;
  font-variant-numeric: tabular-nums;
}
</style>
