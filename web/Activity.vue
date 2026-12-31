<script setup>
import { computed, ref, watch } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({ state: Object, online: Boolean, update: Function })
const open = ref(false),
  idle = ref(''),
  threshold = ref(''),
  summary = ref(''),
  busy = ref(false)
const active = computed(
  () => props.state?.IdleSeconds || props.state?.SummarySeconds,
)
const valid = computed(
  () =>
    (!idle.value ||
      !threshold.value ||
      (/^\d+$/.test(threshold.value) &&
        Number(threshold.value) >= 1 &&
        Number(threshold.value) <= 100)) &&
    [idle.value, summary.value].every(
      (v) =>
        v === '' || (/^\d+$/.test(v) && Number(v) >= 10 && Number(v) <= 86400),
    ),
)
watch(
  () =>
    [
      props.state?.BusyCPU,
      props.state?.IdleSeconds,
      props.state?.SummarySeconds,
    ].join('/'),
  () => {
    threshold.value = String(props.state?.BusyCPU || '')
    idle.value = String(props.state?.IdleSeconds || '')
    summary.value = String(props.state?.SummarySeconds || '')
  },
  { immediate: true },
)
async function update(action) {
  busy.value = true
  try {
    await props.update(
      action === 'monitor'
        ? {
            Action: action,
            Activity: {
              BusyCPU: idle.value ? Number(threshold.value) : 0,
              IdleSeconds: Number(idle.value),
              SummarySeconds: Number(summary.value),
            },
          }
        : { Action: action, QuietSince: props.state.QuietSince },
    )
    if (action === 'monitor') open.value = false
  } catch (e) {
    Notify.create(e.message)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="activity">
    <q-btn
      flat
      dense
      no-caps
      :label="active ? 'Edit monitoring' : 'Monitor activity'"
      :aria-expanded="open"
      @click="open = !open"
    />
    <span v-if="active" class="text-caption">
      {{
        state.IdleSeconds ? 'Quiet alert after ' + state.IdleSeconds + 's' : ''
      }}
      {{
        state.SummarySeconds
          ? ' · Summary every ' + state.SummarySeconds + 's'
          : ''
      }}
    </span>
    <span v-if="state?.BusyCPU"> · Below {{ state.BusyCPU }}% CPU</span>
    <div v-if="open">
      <div class="settings">
        <q-input
          dense
          outlined
          inputmode="numeric"
          v-model="idle"
          label="Quiet alert (seconds)"
        />
        <q-input
          dense
          outlined
          inputmode="numeric"
          v-model="summary"
          label="Summary interval (seconds)"
        />
        <q-btn
          no-caps
          color="primary"
          label="Save monitoring"
          :disable="busy || !valid || !online"
          @click="update('monitor')"
        />
      </div>
      <q-input
        v-if="idle"
        outlined
        dense
        label="CPU activity threshold (%)"
        v-model="threshold"
        maxlength="3"
        inputmode="numeric"
        hint="Optional, 1–100. Samples at or above this value restart the quiet timer."
      />
      <p class="text-caption">
        Enter 10–86400 seconds. Leave a field blank to turn it off. Saving
        restarts both timers. Quiet sessions may still be working.
      </p>
    </div>
    <div v-if="online && state?.Attention" role="status">
      <strong v-if="state.PossibleInput"
        >Check Terminal for a confirmation prompt.</strong
      >
      {{
        state.BusyCPU
          ? 'No output or CPU activity above threshold since'
          : 'No terminal output since'
      }}
      {{ new Date(state.QuietSince).toLocaleTimeString() }}.
      <q-btn
        outline
        dense
        no-caps
        label="Acknowledge"
        :disable="busy"
        @click="update('acknowledge')"
      />
    </div>
    <div class="text-caption" v-if="state?.Latest">
      Last interval · {{ state.Latest.Bytes }} bytes of output ·
      {{ state.Latest.PeakCPU.toFixed(1) }}% peak CPU ·
      {{ Math.round(state.Latest.PeakRSS / 1024) }} MiB peak RSS
    </div>
  </div>
</template>
<style scoped>
.activity {
  margin-top: 8px;
}
.settings {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin: 12px 0;
}
[role='status'] {
  padding: 12px;
  background: var(--hd-c-bg);
  border-left: 4px solid var(--q-warning);
}
</style>
