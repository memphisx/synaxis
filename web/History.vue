<script setup>
import SessionChat from './SessionChat.vue'
import { useChatHistory } from './chatHistory.js'
import EmptyState from './EmptyState.vue'
import { providerIssue, sessionDiagnostic } from './providerIssue.js'
import TranscriptDialog from './TranscriptDialog.vue'
import SessionLabel from './SessionLabel.vue'
import { usageSummary } from './usage.js'
import { computed, ref, watch } from 'vue'
const props = defineProps({
  api: Function,
  owner: Boolean,
  firstAction: String,
  rows: Array,
  nodes: Object,
  connected: Boolean,
  error: String,
  describeLimits: Function,
})
const reading = ref(null)
const { turns, state, reload } = useChatHistory(
  () =>
    props.owner && reading.value && props.nodes[reading.value.client]?.Online
      ? JSON.stringify([reading.value.client, reading.value.ID])
      : '',
  props.api,
)
const archived = computed(() => Array.from(turns.value.values()).reverse())
const emit = defineEmits(['open', 'refresh', 'start'])
const group = ref(null)
const groups = computed(() =>
  [...new Set(props.rows.map((r) => r.Label?.Group).filter(Boolean))].sort(),
)
watch(groups, (list) => {
  if (!list.includes(group.value)) group.value = null
})
const scope = ref('Current')
const delivery = ref('')
const states = {
  watching: 'Watching',
  pending: 'Pending',
  sent: 'Accepted',
  failed: 'Failed',
}
const outcomes = {
  retry: 'Retry scheduled',
  sent: 'Accepted by provider',
  failed: 'Delivery failed',
}
watch(
  () => props.connected && props.rows.some((r) => r.Alert === 'pending'),
  (pending, _, cleanup) => {
    if (!pending) return
    const timer = setInterval(() => emit('refresh'), 10000)
    cleanup(() => clearInterval(timer))
  },
  { immediate: true },
)
const query = ref(''),
  client = ref('All clients'),
  status = ref('All statuses'),
  period = ref('Any time'),
  count = ref(30)
watch(
  [group, delivery, scope, query, client, status, period],
  () => (count.value = 30),
)
const matching = computed(() => {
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
        (!group.value || r.Label?.Group === group.value) &&
        (client.value === 'All clients' || client.value === r.client) &&
        (status.value === 'All statuses' || status.value === r.status) &&
        Date.parse(r.FirstSeen) >= since &&
        [
          r.Label?.Title,
          r.Label?.Group,
          r.Label?.Tags?.join(' '),
          r.ID,
          r.Tool,
          r.Profile,
          r.WorkDir,
          providerIssue(r.ProviderIssue),
          sessionDiagnostic(r.Diagnostic),
          r.status,
          r.client,
        ]
          .join(' ')
          .toLowerCase()
          .includes(query.value.trim().toLowerCase()),
    )
    .sort((a, b) => Number(!!b.Label?.Pinned) - Number(!!a.Label?.Pinned))
})
const counts = computed(() => {
  const result = { watching: 0, pending: 0, sent: 0, failed: 0 }
  for (const row of matching.value)
    if (Object.hasOwn(result, row.Alert)) result[row.Alert]++
  return result
})
const filtered = computed(() =>
  delivery.value
    ? matching.value.filter((row) => row.Alert === delivery.value)
    : matching.value,
)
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
    <template v-if="rows.length || error"
      ><div class="row items-center justify-between">
        <h1>Session history</h1>
        <TranscriptDialog />
        <small>{{ filtered.length }} MATCHES</small>
        <q-btn
          dense
          flat
          no-caps
          label="Refresh history"
          :disable="!connected"
          @click="emit('refresh')"
        />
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
      <q-select
        v-if="groups.length"
        class="q-my-sm"
        outlined
        dense
        clearable
        label="Filter by session group"
        :options="groups"
        v-model="group"
      />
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
      <div
        class="row items-center q-gutter-xs q-mb-md"
        role="group"
        aria-label="Exit alert delivery"
        v-if="!error && (delivery || matching.some((row) => row.Alert))"
      >
        <small>PUSHOVER</small>
        <q-btn
          v-for="(label, key) in states"
          :key="key"
          dense
          no-caps
          :flat="delivery !== key"
          :aria-pressed="delivery === key"
          :color="key === 'failed' && counts.failed ? 'negative' : 'primary'"
          :label="label + ' · ' + counts[key]"
          @click="delivery = delivery === key ? '' : key"
        />
        <q-btn
          v-if="delivery"
          dense
          flat
          no-caps
          label="Clear delivery filter"
          @click="delivery = ''"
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
      <details
        v-for="r in filtered.slice(0, count)"
        :key="r.client + '/' + r.ID"
      >
        <summary>
          <span
            ><b
              >{{ r.Label?.Pinned ? '★ ' : ''
              }}{{ r.Label?.Title || r.Tool + ' · ' + r.Profile }}</b
            >
            <template v-if="r.Label?.Group"> · {{ r.Label.Group }}</template> ·
            {{ r.client }} / {{ r.ID.slice(-8) }}</span
          ><span>{{ r.status }}</span
          ><time>{{ new Date(r.FirstSeen).toLocaleString() }}</time>
        </summary>
        <div class="content">
          <div>
            <b>{{ r.client }} · {{ r.ID }}</b>
            <p v-if="sessionDiagnostic(r.Diagnostic)">
              {{ sessionDiagnostic(r.Diagnostic) }}
            </p>
            <p v-if="providerIssue(r.ProviderIssue)">
              Possible provider issue · {{ providerIssue(r.ProviderIssue) }}
            </p>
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
              Requested limits · {{ describeLimits(r.Limits) }}<br />Exit alert
              ·
              {{ states[r.Alert] || r.Alert || 'Off' }}
              <span v-if="r.Attempts">
                · {{ r.Attempts }}
                {{ r.Attempts === 1 ? 'attempt' : 'attempts' }}</span
              >
            </p>
            <ol
              v-if="r.AlertLog?.length"
              aria-label="Exit alert delivery attempts"
            >
              <li
                v-for="attempt in r.AlertLog"
                :key="attempt.Number"
                :value="attempt.Number"
              >
                {{ outcomes[attempt.Outcome] }} ·
                <time :datetime="attempt.At">{{
                  new Date(attempt.At).toLocaleString()
                }}</time>
              </li>
            </ol>
            <q-btn
              v-if="owner && r.ChatSaved && nodes[r.client]?.ChatHistory"
              no-caps
              flat
              color="primary"
              label="Read conversation"
              :disable="!nodes[r.client].Online"
              @click="reading = r"
            />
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
              A new run reuses the recorded launch settings. Review the
              workspace and limits before starting. Prompts and tasks are
              excluded.
            </p>
          </div>
          <ol>
            <li>First seen · {{ new Date(r.FirstSeen).toLocaleString() }}</li>
            <li v-for="sample in r.Activity?.Summaries" :key="sample.End">
              {{ new Date(sample.End).toLocaleString() }} ·
              {{ sample.Bytes }} bytes · {{ sample.PeakCPU.toFixed(1) }}% peak
              CPU · {{ Math.round(sample.PeakRSS / 1024) }} MiB peak RAM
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
    </template>
    <EmptyState
      v-else
      title="No session history yet"
      message="Start a session to see its activity here."
      :action="firstAction"
      @create="$emit('start')"
    />
    <q-dialog :model-value="!!reading" @update:model-value="reading = null">
      <q-card v-if="reading" class="recorded">
        <div class="row items-center justify-between">
          <strong
            >{{ reading.Tool }} · {{ reading.client }} /
            {{ reading.Profile }}</strong
          ><q-btn flat no-caps label="Close" @click="reading = null" />
        </div>
        <SessionChat
          v-if="nodes[reading.client]?.Online"
          :client="reading.client"
          :profile="reading.Profile"
          :tool="reading.Tool"
          :thread="archived"
          :history-state="state"
          @reload-history="reload"
          read-only
          one-shot
          hermes-stream
          finished
          disabled
        />
        <p v-else>Reconnect the client to read this conversation.</p>
      </q-card>
    </q-dialog>
  </section>
</template>
<style scoped>
.recorded {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  padding: 12px;
  width: min(900px, 96vw);
  max-width: 96vw;
  height: 88dvh;
  background: var(--canvas);
}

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
