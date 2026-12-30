<script setup>
import { computed, ref } from 'vue'
const props = defineProps({
  flows: Array,
  clients: Array,
  description: String,
  node: Object,
  busy: Boolean,
  disabled: Boolean,
})
const emit = defineEmits(['schedule'])
const tools = computed(
  () => props.node?.TaskTools?.filter((tool) => tool !== 'Shell') || [],
)
const tool = ref(tools.value[0])
const profile = ref('default')
const others = ref([])
const at = ref('')
const runs = ref('1')
const interval = ref(1440)
const repeating = computed(() => Number(runs.value) > 1)
const priority = ref(0)
const retry = ref(false)
const supportsRetry = computed(
  () =>
    props.node?.CanReportIssues &&
    props.node.CanRunOnce &&
    (tool.value !== 'Hermes' || props.node.HermesStream),
)
const report = ref(null)
const reportValid = computed(
  () =>
    !report.value ||
    (props.flows.some((f) => f.ID === report.value) &&
      new TextEncoder().encode(props.description).length <= 1024),
)
const delay = ref('')
const cpu = ref('')
const ram = ref('')
function threshold(value, max) {
  return !value || (/^[1-9][0-9]*$/.test(value) && Number(value) <= max)
}
const minutes = ref('')
const invalid = ref(false)
const date = computed(() => new Date(at.value))
const valid = computed(
  () =>
    /^([1-9]|[12][0-9]|3[01])$/.test(runs.value) &&
    (!repeating.value ||
      (Number(delay.value) > 0 && Number(delay.value) < interval.value)) &&
    threshold(cpu.value, 100) &&
    threshold(ram.value, 16777216) &&
    (!retry.value || (supportsRetry.value && Number(delay.value) > 5)) &&
    reportValid.value &&
    tools.value.includes(tool.value) &&
    /^[a-zA-Z0-9_-]{1,48}$/.test(profile.value) &&
    Number.isFinite(date.value.getTime()) &&
    (!delay.value ||
      (/^[1-9][0-9]*$/.test(delay.value) && Number(delay.value) <= 10080)) &&
    (!minutes.value ||
      (props.node.CanTimeRuns &&
        /^[1-9][0-9]*$/.test(minutes.value) &&
        Number(minutes.value) <= 10080)),
)
function schedule() {
  if (!valid.value || props.disabled || props.busy) return
  if (date.value.getTime() <= Date.now()) {
    invalid.value = true
    return
  }
  emit(
    'schedule',
    {
      Candidates: others.value.length
        ? [props.node.Name, ...others.value]
        : undefined,
      RetryRateLimit: retry.value,
      ReportWorkflow: report.value || undefined,
      MaxCPU: Number(cpu.value),
      MinAvailableMiB: Number(ram.value),
      Priority: priority.value,
      MaxDelayMinutes: Number(delay.value),
      At: date.value.toISOString(),
      Tool: tool.value,
      Profile: profile.value,
      TimeoutMinutes: Number(minutes.value),
    },
    Number(runs.value),
    repeating.value ? interval.value : 0,
  )
}
</script>
<template>
  <div class="schedule">
    <p v-if="!tools.length">Select a destination with a task harness.</p>
    <template v-else>
      <q-select
        v-if="flows.length || report"
        clearable
        outlined
        dense
        label="Workflow digest (optional)"
        :options="
          flows.map((f) => ({
            label: f.Name + ' · ' + f.ID.slice(-6),
            value: f.ID,
          }))
        "
        v-model="report"
        emit-value
        map-options
        :error="!reportValid"
        error-message="Use a retained workflow and at most 1024 bytes of context."
      />
      <p v-if="report">
        The reporting harness receives your task description and a fresh
        snapshot of stage numbers, destinations, status, times, latest decisions
        and short commit IDs. Results and terminal text stay private. Choose a
        24-hour interval for daily reports. Reports use the destination profile
        and can incur charges outside the project budget.
      </p>
      <q-input
        outlined
        dense
        stack-label
        label="Local start time"
        type="datetime-local"
        v-model="at"
        @update:model-value="invalid = false"
        :error="invalid"
        error-message="Choose a future time."
      />
      <q-select
        outlined
        dense
        label="Scheduled harness"
        :options="tools"
        v-model="tool"
      />
      <q-input
        outlined
        dense
        label="Scheduled profile"
        v-model="profile"
        maxlength="48"
      />
      <q-select
        v-if="clients.length > 1 || others.length"
        outlined
        dense
        multiple
        use-chips
        label="Additional eligible clients"
        v-model="others"
        :max-values="7"
        :options="clients.filter((c) => c !== node.Name)"
      />
      <p v-if="others.length">
        Any listed machine, including {{ node.Name }}, can receive this prompt.
        The first available machine with the existing profile runs it in its own
        workspace. Check that the workspaces are interchangeable. Retries stay
        on the selected machine.
      </p>
      <q-input
        v-if="node.CanTimeRuns"
        outlined
        dense
        label="Runtime limit (minutes)"
        hint="Optional · 1 to 10080"
        inputmode="numeric"
        v-model="minutes"
      />
      <q-toggle
        v-if="supportsRetry || retry"
        v-model="retry"
        label="Retry one rate-limited failure"
      />
      <p v-if="retry">
        This enables structured output and allows one more attempt per
        occurrence after five minutes. A retry can repeat earlier actions and
        charges. Use repeatable tasks and set the maximum delay above five
        minutes.
      </p>
      <q-input
        dense
        outlined
        label="Maximum host CPU (%)"
        v-model="cpu"
        inputmode="numeric"
        hint="Optional · 1 to 100"
        :error="!threshold(cpu, 100)"
      />
      <q-input
        dense
        outlined
        label="Minimum available RAM (MiB)"
        v-model="ram"
        inputmode="numeric"
        hint="Optional · 1 to 16777216"
        :error="!threshold(ram, 16777216)"
      />
      <p v-if="cpu || ram">
        Dispatch waits for a recent host sample meeting these conditions. This
        does not reserve resources. Set a maximum delay to skip stale runs.
      </p>
      <q-select
        dense
        outlined
        label="Queue priority"
        emit-value
        map-options
        v-model="priority"
        :options="[
          { label: 'High', value: 1 },
          { label: 'Normal', value: 0 },
          { label: 'Low', value: -1 },
        ]"
      />
      <q-input
        dense
        outlined
        label="Maximum delay (minutes)"
        inputmode="numeric"
        hint="Blank waits indefinitely · 1 to 10080"
        v-model="delay"
      />
      <q-input
        v-model="runs"
        inputmode="numeric"
        maxlength="2"
        label="Total runs"
        hint="1 to 31, including the first"
        dense
        outlined
      />
      <q-select
        v-if="repeating"
        v-model="interval"
        label="Repeat every"
        dense
        outlined
        emit-value
        map-options
        :options="[
          { label: 'Hour', value: 60 },
          { label: '24 hours', value: 1440 },
          { label: '7 days', value: 10080 },
        ]"
      />
      <p v-if="repeating">
        Set a maximum delay shorter than the repeat interval. Runs use fixed
        elapsed time across clock changes and can overlap. Last start time is
        {{
          new Date(
            date.getTime() + (Number(runs) - 1) * interval * 60000,
          ).toLocaleString()
        }}.
      </p>
      <p>
        Authorize {{ repeating ? runs + ' runs' : 'one run' }} in the client's
        launch directory. The operator board stores the task description. Leave
        out credentials. If the client is offline or full, work waits for
        capacity, even when the dashboard is closed. Runs past the maximum delay
        are skipped. Provider charges may apply.
      </p>
      <p v-if="valid">
        {{ [node.Name, ...others].join(' or ') }} · {{ tool }} / {{ profile }} ·
        {{
          date.toLocaleString(undefined, {
            dateStyle: 'medium',
            timeStyle: 'long',
          })
        }}
      </p>
      <q-btn
        no-caps
        color="primary"
        :label="repeating ? 'Schedule ' + runs + ' runs' : 'Schedule run'"
        :loading="busy"
        :disable="disabled || !valid"
        @click="schedule"
      />
    </template>
  </div>
</template>
<style scoped>
.schedule {
  grid-column: 1/-1;
  display: grid;
  gap: 14px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
}
.schedule p,
.schedule button {
  grid-column: 1/-1;
  margin: 0;
}
</style>
