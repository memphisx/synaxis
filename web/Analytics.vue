<script setup>
import EmptyState from './EmptyState.vue'
import { computed, ref } from 'vue'
import { dayKey, usageGroups } from './analytics.js'
import { usageSummary, usageText } from './usage.js'
import { exportFile, Notify } from 'quasar'
const props = defineProps({
  firstAction: String,
  rows: Array,
  tasks: Array,
  projects: Array,
  error: String,
})
const dimension = ref('Harness')
const start = ref(''),
  end = ref('')
const dimensions = [
  'Harness',
  'Client',
  'Model',
  'Profile',
  'Workspace',
  'Project',
  'Workflow',
  'Day',
  'Month',
]
const filtered = computed(() =>
  props.rows.filter((r) => {
    const day = dayKey(r.FirstSeen)
    return (
      (!start.value || day >= start.value) && (!end.value || day <= end.value)
    )
  }),
)
const groups = computed(() =>
  usageGroups(filtered.value, dimension.value, props.tasks, props.projects),
)
const summary = computed(() => usageSummary(filtered.value))
const peak = computed(() =>
  groups.value.reduce((n, g) => Math.max(n, g.values.Output || 0), 1),
)
function download() {
  const report = {
    groupBy: dimension.value,
    start: start.value || null,
    end: end.value || null,
    generated: new Date(),
    groups: groups.value,
  }
  if (
    exportFile(
      'synaxis-usage.json',
      JSON.stringify(report, null, 2),
      'application/json',
    ) !== true
  )
    Notify.create('Download unavailable.')
}
</script>
<template>
  <section class="analytics">
    <template v-if="rows.length || error"
      ><div class="row items-center justify-between">
        <h1>Analytics</h1>
        <q-btn
          outline
          color="primary"
          no-caps
          label="Export report"
          :disable="!groups.length || !!error"
          @click="download"
        />
      </div>
      <div class="filters">
        <q-select
          outlined
          dense
          label="Group by"
          v-model="dimension"
          :options="dimensions"
        />
        <q-input
          outlined
          dense
          stack-label
          type="date"
          v-model="start"
          label="From"
        />
        <q-input
          outlined
          dense
          stack-label
          type="date"
          v-model="end"
          label="Through"
        />
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-else-if="end && start > end">
        Choose an end date on or after the start date.
      </p>
      <p v-else-if="!filtered.length">No retained sessions in this period.</p>
      <template v-else>
        <div class="summary">
          <small
            >{{ filtered.length }} SESSIONS · {{ summary.runs }} WITH USAGE ·
            {{ summary.priced }} WITH COST</small
          >
          <h2>{{ summary.text || 'No usage reported' }}</h2>
          <p>
            Dates use local session start times. History keeps up to 250
            sessions per client. Missing values are excluded. Cache counts may
            overlap input counts.
          </p>
        </div>
        <p v-if="dimension === 'Workflow'">
          Workflow attribution uses session links still present on the task
          board. Earlier attempts may have no link.
        </p>
        <small>OUTPUT TOKENS · RELATIVE TO THE HIGHEST GROUP</small>
        <article v-for="g in groups" :key="g.label">
          <div class="row justify-between items-center">
            <b>{{ g.label }}</b
            ><span>{{ g.measured }} / {{ g.sessions }} reporting</span>
          </div>
          <div
            v-if="g.budget"
            :class="{
              'text-negative':
                (g.values.USD || 0) + (g.values.EstimatedUSD || 0) >= g.budget,
            }"
          >
            Target USD {{ g.budget }} · {{ g.priced }} priced sessions in this
            period
            <b
              v-if="
                (g.values.USD || 0) + (g.values.EstimatedUSD || 0) >= g.budget
              "
            >
              · Target reached including estimates</b
            >
          </div>
          <div class="track" aria-hidden="true">
            <div
              :style="{ width: (100 * (g.values.Output || 0)) / peak + '%' }"
            ></div>
          </div>
          <div>
            {{ usageText(g.values) || 'No usage reported' }}
          </div>
        </article>
      </template>
    </template>
    <EmptyState
      v-else
      title="No session usage yet"
      message="Start a session to see resource usage and costs here."
      :action="firstAction"
      @create="$emit('start')"
    />
  </section>
</template>
<style scoped>
.analytics {
  max-width: 1080px;
  margin: auto;
  overflow-wrap: anywhere;
}
.filters {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
}
.summary,
article {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  border-radius: 16px;
  padding: 18px;
  margin: 12px 0;
}
h2 {
  font: 600 19px/1.5 var(--hd-font-family-base);
  letter-spacing: normal;
}
.summary p {
  margin-bottom: 0;
}
.track {
  margin: 10px 0;
  height: 6px;
  background: var(--hd-c-pressed);
  border-radius: 8px;
}
.track div {
  background: var(--hd-c-link);
  height: 100%;
  border-radius: inherit;
}
article b {
  max-width: 100%;
}
</style>
