<script setup>
import { computed, ref, watch } from 'vue'
const props = defineProps({ name: String, load: Function, archived: Boolean })
const opened = ref(props.archived)
const rows = ref([])
const failed = ref(false)
const loading = ref(false)
const end = ref(Date.now())
const selected = ref(null)
const showValues = ref(false)
const columns = 144
const span = 10 * 60 * 1000
const start = computed(() => end.value - 24 * 60 * 60 * 1000)
const clock = (t) =>
  new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
const percent = (n) => (Number.isFinite(n) ? n.toFixed(1) + '%' : '—')
watch(
  [opened, () => props.name],
  ([show, name], _, cleanup) => {
    if (!show) return
    let stopped = false
    const controller = new AbortController()
    async function refresh() {
      if (loading.value) return
      loading.value = true
      try {
        const data = await props.load(name, controller.signal)
        if (stopped) return
        rows.value = data
        end.value = Date.now()
        failed.value = false
      } catch {
        if (!stopped) failed.value = true
      } finally {
        if (!stopped) loading.value = false
      }
    }
    refresh()
    const timer = setInterval(refresh, 60000)
    cleanup(() => {
      stopped = true
      clearInterval(timer)
      controller.abort()
      loading.value = false
    })
  },
  { immediate: true },
)
function bucket(row) {
  return Math.max(
    0,
    Math.min(
      columns - 1,
      Math.floor((Date.parse(row.Stamp) - start.value) / span),
    ),
  )
}
const metrics = computed(() =>
  ['CPU', 'RAM', 'GPU']
    .filter((key) => rows.value.some((r) => Number.isFinite(r[key])))
    .map((key) => {
      const bins = Array(columns).fill(null)
      let peak = null
      for (const r of rows.value) {
        const n = r[key]
        if (!Number.isFinite(n)) continue
        const i = bucket(r)
        if (bins[i] === null || bins[i] < n) bins[i] = n
        if (!peak || peak[key] <= n) peak = r
      }
      return { key, bins, peak }
    }),
)
const readings = computed(() =>
  rows.value
    .filter((r) => selected.value === null || bucket(r) === selected.value)
    .slice()
    .reverse(),
)
function inspect(event) {
  showValues.value = true
  const rect = event.currentTarget.getBoundingClientRect()
  selected.value = Math.max(
    0,
    Math.min(
      columns - 1,
      Math.floor((columns * (event.clientX - rect.left)) / rect.width),
    ),
  )
}
</script>
<template>
  <details class="day" :open="opened" @toggle="opened = $event.target.open">
    <summary>Last 24 hours</summary>
    <template v-if="opened">
      <p v-if="failed" role="alert">Could not refresh resource history.</p>
      <p v-if="!rows.length">
        {{
          loading
            ? 'Loading readings…'
            : 'No readings recorded in the last day.'
        }}
      </p>
      <template v-else>
        <p>
          Ten-minute peaks · Gaps indicate missing readings. Select a bar for
          minute values.
        </p>
        <div v-for="{ key, bins, peak } in metrics" :key="key">
          <div class="row justify-between">
            <b>{{ key === 'GPU' ? 'Busiest GPU' : key }}</b
            ><span
              >Peak {{ percent(peak[key]) }} · {{ clock(peak.Stamp) }}</span
            >
          </div>
          <div class="plot" :class="key" @click="inspect">
            <span
              v-for="(v, i) in bins"
              :key="i"
              :title="clock(start + i * span) + ' · ' + percent(v)"
              :class="{ picked: selected === i }"
              :style="{ height: v === null ? '0' : Math.max(2, v) + '%' }"
            ></span>
          </div>
        </div>
        <div class="row justify-between">
          <small v-for="i in [0, 6, 12, 18, 24]" :key="i">{{
            clock(start + i * 3600000)
          }}</small>
        </div>
        <details
          :open="showValues"
          @toggle="showValues = $event.target.open"
          class="values"
        >
          <summary>
            Minute peaks
            {{ selected === null ? '' : '· ' + clock(start + span * selected) }}
          </summary>
          <button v-if="selected !== null" @click="selected = null">
            All readings
          </button>
          <div
            class="scroll"
            v-if="showValues && readings.length"
            tabindex="0"
            role="region"
            aria-label="Minute peaks"
          >
            <table>
              <thead>
                <tr>
                  <th>Time</th>
                  <th v-for="m in metrics" :key="m.key">{{ m.key }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="r in readings" :key="r.Stamp">
                  <td>{{ clock(r.Stamp) }}</td>
                  <td v-for="m in metrics" :key="m.key">
                    {{ percent(r[m.key]) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else-if="showValues">No samples in this interval.</p>
        </details>
      </template>
    </template>
  </details>
</template>
<style scoped>
.day {
  margin: 8px 0;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
summary,
button {
  color: var(--hd-c-link);
  cursor: pointer;
  padding: 5px 0;
}
button {
  border: none;
  background: transparent;
}
.plot {
  display: grid;
  grid-template-columns: repeat(144, minmax(0, 1fr));
  align-items: end;
  height: 54px;
  background: var(--hd-c-bg);
  margin: 4px 0 10px;
  cursor: crosshair;
}
.plot span {
  background: #2895e4;
}
.RAM span {
  background: #13ab8a;
}
.GPU span {
  background: #9365d9;
}
.plot .picked {
  outline: 2px solid var(--ink);
}
.scroll {
  max-height: 180px;
  overflow: auto;
}
table {
  width: 100%;
  text-align: right;
}
th {
  position: sticky;
  top: 0;
  background: var(--hd-c-bg);
}
td:first-child,
th:first-child {
  text-align: left;
}
</style>
