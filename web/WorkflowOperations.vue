<script setup>
import { computed, onUnmounted, ref } from 'vue'
import { exportFile, Notify } from 'quasar'
import { operations, diagnosis, workflowSummary } from './operations.js'
const props = defineProps({
  nodes: Object,
  flow: Object,
  rows: Array,
  error: String,
})
const emit = defineEmits(['inspect'])
const now = ref(Date.now())
const timer = setInterval(() => {
  now.value = Date.now()
}, 1000)
onUnmounted(() => clearInterval(timer))
const report = computed(() => operations(props.flow, props.rows, now.value))
const summary = computed(() => workflowSummary(props.flow, report.value))
function download() {
  if (
    exportFile(
      'synaxis-workflow.txt',
      summary.value.text,
      'text/plain;charset=utf-8',
    ) !== true
  )
    Notify.create('Could not download the report.')
}
</script>
<template>
  <section aria-label="Workflow operations" class="operations">
    <header>
      <strong>Operations · {{ flow.Name }}</strong>
      <span v-if="error" role="status">{{ error }}</span>
      <span v-else-if="report.linked"
        >Cost reported for {{ report.usage.priced }} of
        {{ report.linked }} linked runs</span
      >
    </header>
    <p>{{ summary.headline }}</p>
    <q-btn
      flat
      dense
      no-caps
      label="Download workflow summary"
      @click="download"
    />
    <p v-if="!error && report.usage.text">{{ report.usage.text }}</p>
    <div v-for="[number, runs] in report.stages" :key="number" class="stage">
      <b
        >Stage {{ number }}
        <small v-if="runs.length > 1">· {{ runs.length }} parallel</small></b
      >
      <div class="runs">
        <details
          v-for="{ task, state, row, duration, usage, previous } in runs"
          :key="task.ID"
          :class="task.Status"
        >
          <summary>
            <b>{{ task.To }}</b> · {{ state }}
            <span v-if="previous.length">
              · {{ previous.length + (task.OlderAttempts || 0) }} previous</span
            >
            <span v-if="duration && !error"> · {{ duration }}</span>
          </summary>
          <p v-if="diagnosis(task.Status, row?.status)">
            {{ diagnosis(task.Status, row?.status) }}
          </p>
          <p>{{ task.Description }}</p>
          <template v-if="row && !error">
            <p>{{ row.Tool }} / {{ row.Profile }} · {{ row.status }}</p>
            <p v-if="usage">{{ usage }}</p>
          </template>
          <p v-else-if="task.SessionID">Session history unavailable</p>
          <p v-if="task.Result"><b>Result</b> · {{ task.Result }}</p>
          <code v-if="task.Handoff">{{ task.Handoff.Head }}</code>
          <p v-if="task.OlderAttempts">
            {{ task.OlderAttempts }} older attempts omitted from totals
          </p>
          <details v-for="(run, index) in previous" :key="run.SessionID">
            <summary>
              Attempt {{ (task.OlderAttempts || 0) + index + 1 }} ·
              {{
                run.Status === 'review'
                  ? 'Returned before publication'
                  : run.Status
              }}<span v-if="run.duration"> · {{ run.duration }}</span>
            </summary>
            <p>Returned {{ new Date(run.Reopened).toLocaleString() }}</p>
            <p v-if="run.row">
              {{ run.row.Tool }} / {{ run.row.Profile }} · {{ run.row.status }}
            </p>
            <p v-else>Session history unavailable</p>
            <p v-if="diagnosis(run.Status, run.row?.status)">
              {{ diagnosis(run.Status, run.row?.status) }}
            </p>
            <p v-if="run.usage">{{ run.usage }}</p>
            <p v-if="run.RunDir">{{ run.RunDir }}</p>
            <code v-if="run.BaseCommit">{{ run.BaseCommit }}</code>
            <q-btn
              v-if="
                nodes?.[task.To]?.Sessions?.some((s) => s.ID === run.SessionID)
              "
              flat
              no-caps
              label="Open previous session"
              @click="
                emit('inspect', { To: task.To, SessionID: run.SessionID })
              "
            />
          </details>
        </details>
      </div>
    </div>
    <details v-if="report.events.length">
      <summary>Workflow decisions ({{ report.events.length }})</summary>
      <p v-for="(event, i) in report.events" :key="event.id + i">
        {{ new Date(event.At).toLocaleString() }} · Stage {{ event.number }} ·
        {{ event.client }} · {{ event.Action
        }}<span v-if="event.By"> · by {{ event.By }}</span>
      </p>
    </details>
  </section>
</template>
<style scoped>
.operations {
  margin: 20px 0;
  overflow-wrap: anywhere;
}
header {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
}
.stage {
  border-left: 2px solid var(--hd-c-divider);
  padding: 0 0 14px 16px;
  margin-left: 6px;
}
.stage:first-of-type {
  margin-top: 14px;
}
.stage > b::before {
  content: '';
  display: inline-block;
  background: var(--hd-c-link);
  width: 10px;
  height: 10px;
  border-radius: 50%;
  margin: 0 12px 0 -22px;
}
.runs {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
  gap: 10px;
  margin-top: 6px;
}
details {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  border-radius: 12px;
  padding: 12px;
}
.running,
.review {
  border-color: var(--hd-c-link);
}
details details {
  margin-top: 10px;
}
summary {
  cursor: pointer;
}
p {
  white-space: pre-wrap;
  margin: 8px 0 0;
}
</style>
