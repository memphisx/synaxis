<script setup>
import { ref, watch } from 'vue'
const props = defineProps({ host: Object, compact: Boolean })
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
    if (h.Trend?.length) {
      samples.value = h.Trend.map((s) => ({
        stamp: s.Stamp,
        cpu: s.CPU,
        ram: s.RAM,
      }))
      return
    }
    if (!stamp || !Number.isFinite(Date.parse(stamp))) return
    const cpu = Number.isFinite(h.CPU) ? h.CPU : null
    const ram =
      h.Memory && Number.isFinite(h.Available)
        ? 100 * (1 - h.Available / h.Memory)
        : null
    samples.value = [...samples.value.slice(-59), { stamp, cpu, ram }]
  },
  { immediate: true },
)
function series(key) {
  let pen = 'M'
  const values = samples.value.slice(-60)
  return values
    .map((s, i) => {
      if (!Number.isFinite(s[key])) {
        pen = 'M'
        return ''
      }
      const point =
        pen +
        (i * 78) / (values.length - 1) +
        ' ' +
        (15 - Math.max(0, Math.min(100, s[key])) * 0.14)
      pen = 'L'
      return point
    })
    .join(' ')
}
function percent(key) {
  const h = props.host
  const value =
    key === 'cpu'
      ? h.CPU
      : h.Memory && Number.isFinite(h.Available)
        ? 100 * (1 - h.Available / h.Memory)
        : null
  return Number.isFinite(value) ? Math.round(value) + '%' : '—'
}
</script>
<template>
  <span class="mini-trends" v-if="compact">
    <span v-for="key in ['cpu', 'ram']" :key="key">
      <svg
        v-if="samples.length > 1"
        viewBox="0 0 78 16"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path
          :d="series(key)"
          fill="none"
          :stroke="key === 'cpu' ? '#2895e4' : '#13ab8a'"
          stroke-width="1.6"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <span>{{ key.toUpperCase() }}</span
      ><b>{{ percent(key) }}</b>
    </span>
  </span>
  <template v-else>
    <div v-if="host.Uptime" class="row justify-between">
      <span>Uptime</span
      ><span
        >{{ Math.floor(host.Uptime / 3600) }} h
        {{ Math.floor(host.Uptime / 60) % 60 }} min</span
      >
    </div>
    <div v-if="host.Load" class="row justify-between">
      <span>Load · 1 / 5 / 15 min</span
      ><span>{{ host.Load.map((v) => v.toFixed(2)).join(' / ') }}</span>
    </div>
    <div v-for="gpu in host.GPUs" :key="gpu.Card" class="row justify-between">
      <span>GPU {{ gpu.Card }}</span
      ><span
        >{{ gpu.Busy }}% busy
        <template v-if="gpu.Total"
          >· {{ Math.round(gpu.Used / 1048576) }} /
          {{ Math.round(gpu.Total / 1048576) }} MiB VRAM</template
        ></span
      >
    </div>
    <div v-if="host.Network" class="row justify-between">
      <span>Network</span
      ><span
        >↓ {{ rate(host.Network.Receive) }} · ↑
        {{ rate(host.Network.Send) }}</span
      >
    </div>
    <p v-if="host.TrendError" role="alert">
      Client could not persist host usage history.
    </p>
    <details v-if="samples.length">
      <summary>Recent host usage · {{ samples.length }} samples</summary>
      <p>
        {{
          host.Trend?.length
            ? 'One sample per minute retained by this client for up to one hour.'
            : 'Up to 60 samples while this page is open.'
        }}
        Times use this browser’s clock zone.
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
            :title="
              time(s.stamp) + ' · ' + (s[metric]?.toFixed(1) ?? '—') + '%'
            "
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
</template>
<style scoped>
.mini-trends {
  display: grid;
  gap: 2px;
  flex: none;
  font-size: 11px;
  line-height: 16px;
  font-variant-numeric: tabular-nums;
}
.mini-trends > span {
  display: flex;
  align-items: center;
  justify-content: end;
  gap: 4px;
}
.mini-trends svg {
  width: clamp(40px, 16cqi, 88px);
  height: 16px;
  margin-right: 3px;
}
.mini-trends b {
  min-width: 4.6ch;
  text-align: right;
}
.mini-trends span span {
  color: var(--muted);
}
@container (max-width:330px) {
  .mini-trends svg {
    width: 36px;
  }
}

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
