<script setup>
import { ref, computed } from 'vue'
import { batchPlan, eligible, updateLabel } from './updates.js'
const props = defineProps({ nodes: Object, api: Function, connected: Boolean })
const scope = ref([])
const limit = ref(1)
const rollout = computed(
  () => Object.values(props.nodes).find((n) => n.Rollout)?.Rollout,
)
const message = ref('')
const busy = computed(() => rollout.value && !rollout.value.Message)
const completed = computed(
  () => rollout.value?.Items.filter((p) => p.Done).length,
)
const queue = computed(() =>
  rollout.value?.Items.filter((p) => !p.Done && p.Started.startsWith('0001')),
)
const running = computed(() =>
  rollout.value?.Items.filter((p) => !p.Done && !p.Started.startsWith('0001')),
)
const available = computed(() => batchPlan(props.nodes))
const rows = computed(() =>
  Object.entries(props.nodes).filter(([, n]) => n.Update),
)
async function check(name) {
  try {
    await props.api({ Node: name, Action: 'update-client', Operation: 'check' })
    message.value = 'Requested a release check on ' + name
  } catch (e) {
    message.value = e.message
  }
}
async function stop() {
  try {
    await props.api({ Action: 'stop-rollout', ID: rollout.value.ID })
    message.value = ''
  } catch (e) {
    message.value = e.message
  }
}
async function start() {
  try {
    await props.api({
      Action: 'start-rollout',
      Batch: {
        Limit: limit.value,
        Items: scope.value.map(({ name, tag, target }) => ({
          Name: name,
          Tag: tag,
          Target: target,
        })),
      },
    })
    scope.value = []
    message.value = ''
  } catch (e) {
    message.value = e.message
  }
}
</script>
<template>
  <details v-if="rows.length" class="updates surface">
    <summary>Client updates · {{ available.length }} available</summary>
    <div class="update-row" v-for="[name, node] in rows" :key="name">
      <div>
        <strong>{{ name }}</strong> · {{ node.ClientBuild?.slice(0, 10) }}<br />
        <span>{{ updateLabel(node) }}</span>
        <small v-if="node.Update.Development"
          >Build locally with <code>synaxis update --build</code></small
        >
        <small v-else-if="node.Update.Policy === 'manual'"
          >To allow release updates, run
          <code>synaxis update policy managed</code> on this client.</small
        >
        <small v-else-if="node.Update.Policy === 'automatic'"
          >Updates during scheduled maintenance.</small
        >
        <details v-if="node.Update.History?.length">
          <summary>Update history</summary>
          <p v-for="e in node.Update.History" :key="e.At">
            {{ new Date(e.At).toLocaleString() }} · {{ e.From.slice(0, 10) }} →
            {{ e.To.slice(0, 10) }} · {{ e.Result }}
          </p>
        </details>
      </div>
      <div v-if="eligible(node) && !busy && connected">
        <q-btn
          flat
          dense
          no-caps
          color="primary"
          label="Check"
          :aria-label="'Check ' + name"
          @click="check(name)"
        />
        <q-btn
          v-if="node.Update.Available"
          flat
          dense
          no-caps
          color="primary"
          label="Update"
          :aria-label="'Update ' + name"
          @click="scope = batchPlan(nodes, name)"
        />
      </div>
    </div>
    <q-btn
      v-if="available.length > 1 && !busy && !scope.length"
      no-caps
      flat
      color="primary"
      label="Update eligible clients"
      :disable="!connected"
      @click="scope = available"
    />
    <div v-if="scope.length">
      <p>
        Update {{ scope.map((p) => p.name + ' to ' + p.tag).join(', ') }}? Each
        client will wait for active sessions to finish before restarting. You
        can close the dashboard after starting.
      </p>
      <template v-if="scope.length > 1"
        >At a time
        <q-btn
          v-for="n in Math.min(4, scope.length)"
          :key="n"
          flat
          dense
          :aria-pressed="n === limit"
          :color="n === limit ? 'primary' : undefined"
          :label="n"
          @click="limit = n"
        />
      </template>
      <q-btn
        color="primary"
        no-caps
        label="Start update"
        :disable="!connected"
        @click="start"
      />
      <q-btn flat no-caps label="Cancel" @click="scope = []" />
    </div>
    <div v-if="busy" role="status">
      {{ completed }} complete · {{ queue.length }} queued ·
      {{ running.map((p) => p.name).join(', ') }} in progress
      <q-btn v-if="busy" flat no-caps label="Stop dispatch" @click="stop()" />
    </div>
    <p v-if="message || rollout?.Message" role="status">
      {{ message || rollout.Message }}
    </p>
  </details>
</template>
<style scoped>
.updates {
  padding: 10px 14px;
  overflow-wrap: anywhere;
  min-width: 0;
}
summary {
  cursor: pointer;
  font-weight: 600;
}
.update-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  justify-content: space-between;
  border-top: 1px solid var(--line);
  padding: 8px 0;
}
small,
.update-row span {
  display: block;
  color: var(--muted);
  font-size: 13px;
}
.update-row summary {
  font-size: 13px;
  color: var(--link);
}
</style>
