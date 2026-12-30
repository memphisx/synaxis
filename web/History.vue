<script setup>
import SessionLabel from './SessionLabel.vue'
import { usageSummary } from './usage.js'
import { computed, ref, watch } from 'vue'
const props = defineProps({
  api: Function,
  rows: Array,
  nodes: Object,
  connected: Boolean,
  error: String,
  describeLimits: Function,
})
defineEmits(['open', 'refresh'])
const scope = ref('Current')
const query = ref(''),
  client = ref('All clients'),
  status = ref('All statuses'),
  period = ref('Any time'),
  count = ref(30)
watch([scope, query, client, status, period], () => (count.value = 30))
const filtered = computed(() => {
  const since =
    period.value === 'Any time'
      ? 0
      : Date.now() - (period.value === 'Last 24 hours' ? 1 : 7) * 86400000
  return props.rows
    .filter(
      (r) =>
        (scope.value === 'All' ||
          (scope.value === 'Pinned'
            ? r.Label?.Pinned
            : scope.value === 'Archived'
              ? r.Label?.Archived
              : !r.Label?.Archived)) &&
        (client.value === 'All clients' || client.value === r.client) &&
        (status.value === 'All statuses' || status.value === r.status) &&
        Date.parse(r.FirstSeen) >= since &&
        [
          r.Label?.Title,
          r.Label?.Tags?.join(' '),
          r.ID,
          r.Tool,
          r.Profile,
          r.WorkDir,
          r.status,
          r.client,
        ]
          .join(' ')
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()),
    )
    .sort((a, b) => Number(!!b.Label?.Pinned) - Number(!!a.Label?.Pinned))
})
const usage = computed(() => usageSummary(filtered.value))
function canRepeat(row) {
  const node = props.nodes[row.client]
  return (
    props.connected &&
    node?.Online &&
    node.Tools?.includes(row.Tool) &&
    (!row.WorkDir || node.CanSetWorkDir) &&
    (!row.Limits?.Mode || row.Limits.Mode === node.LimitMode)
  )
}
</script>
<template>
  <section class="history">
    <div class="row items-center justify-between">
      <h1>Session history</h1>
      <small>{{ filtered.length }} MATCHES</small>
    </div>
    <div class="row q-gutter-xs" role="group" aria-label="History view">
      <q-btn
        v-for="option in ['Current', 'Pinned', 'Archived', 'All']"
        :key="option"
        :label="option"
        dense
        no-caps
        color="primary"
        :flat="option !== scope"
        :aria-pressed="scope === option"
        @click="scope = option"
      />
    </div>
    <div class="filters">
      <q-input
        dense
        outlined
        label="Search sessions or paths"
        v-model="query"
      />
      <q-select
        dense
        outlined
        label="Client"
        v-model="client"
        :options="['All clients', ...new Set(rows.map((r) => r.client))]"
      />
      <q-select
        dense
        outlined
        label="Status"
        v-model="status"
        :options="['All statuses', ...new Set(rows.map((r) => r.status))]"
      />
      <q-select
        dense
        outlined
        label="First seen"
        v-model="period"
        :options="['Any time', 'Last 24 hours', 'Last 7 days']"
      />
    </div>
    <aside
      v-if="usage.runs && !error"
      class="q-mb-md"
      aria-label="Reported usage"
    >
      <b>{{ usage.text }}</b>
      <div class="text-caption">
        Usage reported by {{ usage.runs }} of {{ filtered.length }} matching
        sessions · Cost reported by {{ usage.priced }}
      </div>
    </aside>
    <p v-if="error" class="text-negative">{{ error }}</p>
    <p v-else-if="!filtered.length">No matching sessions.</p>
    <details v-for="r in filtered.slice(0, count)" :key="r.client + '/' + r.ID">
      <summary>
        <span
          ><b
            >{{ r.Label?.Pinned ? '★ ' : ''
            }}{{ r.Label?.Title || r.Tool + ' · ' + r.Profile }}</b
          >
          · {{ r.client }} / {{ r.ID.slice(-8) }}</span
        ><span>{{ r.status }}</span
        ><time>{{ new Date(r.FirstSeen).toLocaleString() }}</time>
      </summary>
      <div class="content">
        <div>
          <b>{{ r.client }} · {{ r.ID }}</b>
          <p>
            {{ r.Tool }} · {{ r.Profile }}
            {{ r.Label?.Tags?.map((t) => '#' + t).join(' ') }}
          </p>
          <SessionLabel
            :api="api"
            :connected="connected"
            :row="r"
            @saved="$emit('refresh')"
          />
          <details v-if="r.Permissions?.length">
            <summary>Tool permission history</summary>
            <p v-for="d in r.Permissions" :key="d.At">
              {{ d.Tool }} · {{ d.Decision }} ·
              {{ new Date(d.At).toLocaleString() }}
            </p>
          </details>
          <p v-if="r.Usage">{{ usageSummary([r]).text }}</p>
          <p v-if="r.WorkDir">{{ r.WorkDir }}</p>
          <p>
            Requested limits · {{ describeLimits(r.Limits) }}<br />Pushover ·
            {{ r.Alert || 'Off' }}
          </p>
          <q-btn
            v-if="nodes[r.client]?.Sessions?.some((s) => s.ID === r.ID)"
            no-caps
            color="primary"
            label="View session"
            @click="$emit('open', r.client, r.ID)"
          />
          <q-btn
            flat
            no-caps
            label="Prepare similar session"
            :disable="!canRepeat(r)"
            @click="
              $emit('open', r.client, null, {
                tool: r.Tool,
                profile: r.Profile,
                workDir: r.WorkDir,
                limits: r.Limits,
              })
            "
          />
          <p class="text-caption">
            A new run reuses the recorded launch settings. Review the workspace
            and limits before starting. Prompts and tasks are excluded.
          </p>
        </div>
        <ol>
          <li>First seen · {{ new Date(r.FirstSeen).toLocaleString() }}</li>
          <li v-for="sample in r.Activity?.Summaries" :key="sample.End">
            {{ new Date(sample.End).toLocaleString() }} ·
            {{ sample.Bytes }} bytes · {{ sample.PeakCPU.toFixed(1) }}% peak CPU
            · {{ Math.round(sample.PeakRSS / 1024) }} MiB peak RAM
          </li>
          <li v-if="r.Ended">
            End observed · {{ new Date(r.Ended).toLocaleString() }}
          </li>
        </ol>
      </div>
    </details>
    <q-btn
      v-if="count < filtered.length"
      flat
      no-caps
      label="Show more"
      @click="count += 30"
    />
  </section>
</template>
<style scoped>
.history {
  grid-column: 1/-1;
  overflow-wrap: anywhere;
}
.filters,
.content {
  display: grid;
  gap: 16px;
  grid-template-columns: 2fr repeat(3, minmax(0, 1fr));
  margin: 16px 0;
}
details {
  border-top: 1px solid var(--hd-c-divider);
}
summary {
  display: grid;
  grid-template-columns: 2fr 1fr 1fr;
  gap: 14px;
  cursor: pointer;
  padding: 18px 0;
}
summary span:first-child:before {
  content: '▸ ';
  color: var(--hd-c-link);
}
details[open] summary span:first-child:before {
  content: '▾ ';
}
.content {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 16px;
  background: var(--hd-c-bg);
  border-radius: 12px;
}
li {
  margin-bottom: 12px;
}
@media (max-width: 1110px) {
  .filters {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 680px) {
  .content,
  .filters,
  summary {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
}
</style>
