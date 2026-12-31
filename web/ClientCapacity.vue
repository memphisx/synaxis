<script setup>
import { ref, computed, watch, onUnmounted } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  node: Object,
  api: Function,
  online: Boolean,
  running: Number,
})
const policy = computed(() => props.node.Capacity)
const warnings = ref({})
const metrics = ['CPU', 'RAM', 'GPU']
const limit = ref(String(policy.value.Limit))
const perProfile = ref(String(policy.value.PerProfile || 0))
const hostUSD = ref('0'),
  profileUSD = ref('0')
const validCost = (value) =>
  /^\d+(\.\d{1,6})?$/.test(value) && Number(value) <= 1e9
const pending = ref(false)
function localDate(value) {
  if (!value) return ''
  const date = new Date(value)
  return new Date(+date - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16)
}
const start = ref(''),
  end = ref(''),
  group = ref('')
const datesValid = computed(() => {
  const duration = Date.parse(end.value) - Date.parse(start.value)
  return (
    (!start.value && !end.value) || (duration > 0 && duration <= 31 * 86400000)
  )
})
const changed = computed(
  () =>
    metrics.some(
      (k) => Number(warnings.value[k]) !== (policy.value.Warnings?.[k] || 0),
    ) ||
    Number(hostUSD.value) !== (policy.value.HostUSD || 0) ||
    Number(profileUSD.value) !== (policy.value.ProfileUSD || 0) ||
    group.value !== (policy.value.Group || '') ||
    start.value !== localDate(policy.value.Maintenance?.Start) ||
    end.value !== localDate(policy.value.Maintenance?.End),
)
const valid = computed(
  () =>
    metrics.every((k) => /^(0|[1-9][0-9]?|100)$/.test(warnings.value[k])) &&
    datesValid.value &&
    validCost(hostUSD.value) &&
    validCost(profileUSD.value) &&
    /^[a-zA-Z0-9_-]{0,48}$/.test(group.value) &&
    /^([1-9]|1[012])$/.test(limit.value) &&
    /^(0|[1-9]|1[012])$/.test(perProfile.value),
)
let timer
onUnmounted(() => clearTimeout(timer))
watch(
  () =>
    [
      JSON.stringify(policy.value),
      policy.value.Drain,
      policy.value.PerProfile,
      props.node.CapacityError,
    ].join(),
  () => {
    warnings.value = Object.fromEntries(
      metrics.map((k) => [k, String(policy.value.Warnings?.[k] || 0)]),
    )
    hostUSD.value = String(policy.value.HostUSD || 0)
    profileUSD.value = String(policy.value.ProfileUSD || 0)
    start.value = localDate(policy.value.Maintenance?.Start)
    end.value = localDate(policy.value.Maintenance?.End)
    group.value = policy.value.Group || ''
    limit.value = String(policy.value.Limit)
    perProfile.value = String(policy.value.PerProfile || 0)
    pending.value = false
    clearTimeout(timer)
  },
  { immediate: true },
)
function clearWindow() {
  start.value = end.value = ''
}
async function update(drain) {
  if (pending.value || !props.online) return
  pending.value = true
  try {
    await props.api({
      Action: 'capacity',
      Node: props.node.Name,
      Capacity: {
        Warnings:
          drain !== policy.value.Drain
            ? policy.value.Warnings
            : props.node.CanWarnHost &&
                metrics.some((k) => Number(warnings.value[k]))
              ? Object.fromEntries(
                  metrics.map((k) => [k, Number(warnings.value[k])]),
                )
              : undefined,
        HostUSD:
          drain === policy.value.Drain
            ? Number(hostUSD.value)
            : policy.value.HostUSD,
        ProfileUSD:
          drain === policy.value.Drain
            ? Number(profileUSD.value)
            : policy.value.ProfileUSD,
        Group: drain === policy.value.Drain ? group.value : policy.value.Group,
        Maintenance:
          drain !== policy.value.Drain
            ? policy.value.Maintenance
            : start.value
              ? {
                  Start: new Date(start.value).toISOString(),
                  End: new Date(end.value).toISOString(),
                }
              : null,
        Limit:
          drain === policy.value.Drain
            ? Number(limit.value)
            : policy.value.Limit,
        Drain: drain,
        PerProfile:
          drain === policy.value.Drain
            ? Number(perProfile.value)
            : policy.value.PerProfile,
      },
    })
    if (pending.value)
      timer = setTimeout(() => {
        pending.value = false
        Notify.create('Check the reported capacity before trying again.')
      }, 12000)
  } catch (e) {
    pending.value = false
    Notify.create(e.message)
  }
}
</script>
<template>
  <details class="q-my-md">
    <summary>
      Session capacity · {{ running }} / {{ policy.Limit }}
      <span v-if="policy.PerProfile">
        · {{ policy.PerProfile }} per profile</span
      >
      {{ policy.Drain ? (running ? '· Draining' : '· Drained') : '' }}
    </summary>
    <p>
      Draining blocks new sessions, follow-ups and supervisor launches. Running
      sessions continue. Changes persist on this client.
    </p>
    <div class="row items-center q-gutter-sm">
      <q-input
        dense
        outlined
        label="Concurrent sessions"
        v-model="limit"
        maxlength="2"
        inputmode="numeric"
        :disable="!online || pending"
        hint="1 to 12 per client"
        :error="!valid"
      />
      <q-input
        v-if="node.CanLimitProfiles"
        dense
        outlined
        label="Sessions per profile"
        v-model="perProfile"
        maxlength="2"
        inputmode="numeric"
        :disable="!online || pending"
        hint="0 uses the client limit"
        :error="!/^(0|[1-9]|1[012])$/.test(perProfile)"
      />
      <div v-if="node.CanWarnHost">
        <b>Host warnings</b>
        <p>
          Warn after three consecutive readings at or above a threshold. Zero
          disables a warning.
          {{
            node.Pushover
              ? 'The server also sends alerts when the dashboard is closed.'
              : 'Dashboard alerts only.'
          }}
        </p>
        <div class="row q-col-gutter-sm">
          <div class="col-4" v-for="metric in metrics" :key="metric">
            <q-input
              dense
              outlined
              :label="metric + ' warning (%)'"
              v-model="warnings[metric]"
              inputmode="numeric"
              maxlength="3"
              :disable="pending"
              :error="!/^(0|[1-9][0-9]?|100)$/.test(warnings[metric])"
            />
          </div>
        </div>
      </div>
      <template v-if="node.CanSetBudgets">
        <q-input
          dense
          outlined
          label="Client budget (USD)"
          v-model="hostUSD"
          inputmode="decimal"
          :disable="pending"
          :error="!validCost(hostUSD)"
        />
        <q-input
          dense
          outlined
          label="Budget per profile (USD)"
          v-model="profileUSD"
          inputmode="decimal"
          :disable="pending"
          :error="!validCost(profileUSD)"
        />
        <p>
          Zero disables a limit. New launches pause when retained costs and
          estimates reach either threshold. Missing prices and ongoing work can
          cause overspend.
        </p>
      </template>
      <template v-if="node.CanScheduleMaintenance">
        <q-input
          outlined
          dense
          label="Machine group"
          maxlength="48"
          v-model="group"
          :disable="pending"
          hint="Letters, digits, hyphens or underscores"
        />
        <q-input
          outlined
          dense
          type="datetime-local"
          stack-label
          label="Maintenance starts"
          v-model="start"
          :disable="pending"
        />
        <q-input
          outlined
          dense
          type="datetime-local"
          stack-label
          label="Maintenance ends"
          v-model="end"
          :disable="pending"
        />
        <q-btn
          flat
          no-caps
          v-if="start || end"
          label="Clear window"
          :disable="pending"
          @click="clearWindow"
        />
        <p :class="{ 'text-negative': !datesValid }">
          Choose both times in local time, up to 31 days apart. Launches resume
          when maintenance ends unless manual drain is on.
        </p>
      </template>
      <q-btn
        flat
        dense
        no-caps
        label="Save capacity"
        color="primary"
        :disable="
          !online ||
          pending ||
          !valid ||
          (!changed &&
            Number(limit) === policy.Limit &&
            Number(perProfile) === (policy.PerProfile || 0))
        "
        @click="update(policy.Drain)"
      />
      <q-btn
        outline
        dense
        no-caps
        :label="policy.Drain ? 'Resume launches' : 'Drain client'"
        :disable="!online || pending"
        @click="update(!policy.Drain)"
      />
    </div>
    <p v-if="pending" role="status">Waiting for client confirmation…</p>
    <p v-if="node.CapacityError" role="alert" class="text-negative">
      The client could not save the last capacity change.
    </p>
  </details>
</template>
<style scoped>
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  font-weight: 600;
}
p {
  margin: 10px 0;
}
</style>
