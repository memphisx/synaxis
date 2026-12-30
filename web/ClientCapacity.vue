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
const limit = ref(String(policy.value.Limit))
const perProfile = ref(String(policy.value.PerProfile || 0))
const pending = ref(false)
const valid = computed(
  () =>
    /^([1-9]|1[012])$/.test(limit.value) &&
    /^(0|[1-9]|1[012])$/.test(perProfile.value),
)
let timer
onUnmounted(() => clearTimeout(timer))
watch(
  () =>
    [
      policy.value.Limit,
      policy.value.Drain,
      policy.value.PerProfile,
      props.node.CapacityError,
    ].join(),
  () => {
    limit.value = String(policy.value.Limit)
    perProfile.value = String(policy.value.PerProfile || 0)
    pending.value = false
    clearTimeout(timer)
  },
)
async function update(drain) {
  if (pending.value || !props.online) return
  pending.value = true
  try {
    await props.api({
      Action: 'capacity',
      Node: props.node.Name,
      Capacity: {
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
          (Number(limit) === policy.Limit &&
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
