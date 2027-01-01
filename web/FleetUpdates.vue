<script setup>
import { ref, computed, watch } from 'vue'
import { batchPlan, eligible, updateLabel } from './updates.js'
const props = defineProps({ nodes: Object, api: Function, connected: Boolean })
const scope = ref([])
const limit = ref(1)
const rollout = computed(
  () => Object.values(props.nodes).find((n) => n.Rollout)?.Rollout,
)
const message = ref('')
const submitting = ref(false)
watch(scope, (v) => {
  limit.value = Math.min(Math.max(1, v.length), limit.value)
})
watch(
  () => rollout.value?.ID,
  () => {
    scope.value = []
    message.value = ''
  },
)
const selectedChanged = computed(() =>
  scope.value.some(
    (item) =>
      !available.value.some(
        (p) =>
          p.name === item.name &&
          p.target === item.target &&
          p.tag === item.tag,
      ),
  ),
)
function stateOf(name, node) {
  const item = rollout.value?.Items.find((i) => i.Name === name)
  if (!busy.value || !item) return updateLabel(node)
  if (item.Done) return 'Updated · ' + item.Tag
  if (!node.Online) return 'Waiting for connection'
  if (item.Started.startsWith('0001')) return 'Queued · ' + item.Tag
  return node.Update.Draining
    ? 'Waiting for sessions to finish'
    : 'Updating to ' + item.Tag
}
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
  if (submitting.value || selectedChanged.value || busy.value) return
  submitting.value = true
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
  } finally {
    submitting.value = false
  }
}
</script>
<template>
  <details v-if="rows.length || busy" class="updates surface">
    <summary>
      Client updates
      <span v-if="busy"
        >· {{ completed }} of {{ rollout.Items.length }} complete</span
      ><span v-else-if="available.length"
        >· {{ available.length }} available</span
      >
    </summary>
    <div v-if="busy" class="progress" role="status">
      <q-linear-progress
        rounded
        size="6px"
        :value="completed / rollout.Items.length"
        aria-label="Update progress"
      />
      <div class="row items-center justify-between">
        <span>{{ queue.length }} queued · {{ running.length }} in progress</span
        ><q-btn flat dense no-caps label="Stop dispatch" @click="stop()" />
      </div>
    </div>
    <div class="update-row" v-for="[name, node] in rows" :key="name">
      <div>
        <strong>{{ name }}</strong>
        <code v-if="!node.Update.Development">{{
          node.ClientBuild?.slice(0, 8)
        }}</code>
        <span>{{ stateOf(name, node) }}</span>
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
    <div v-if="scope.length && !busy" class="review">
      <p>
        Update {{ scope.map((p) => p.name + ' to ' + p.tag).join(', ') }}? Each
        client will wait for active sessions to finish before restarting. You
        can close the dashboard after starting.
      </p>
      <div
        v-if="scope.length > 1"
        class="parallel"
        role="group"
        aria-label="Concurrent updates"
      >
        <span>At a time</span>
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
      </div>
      <p role="alert" v-if="selectedChanged">
        Availability changed. Cancel and review the client list.
      </p>
      <q-btn
        color="primary"
        no-caps
        label="Start update"
        :loading="submitting"
        :disable="!connected || selectedChanged"
        @click="start"
      />
      <q-btn flat no-caps label="Cancel" @click="scope = []" />
    </div>
    <p v-if="message || rollout?.Message" role="status">
      {{ message || rollout.Message }}
    </p>
  </details>
</template>
<style scoped>
.review,
.progress {
  border-top: 1px solid var(--line);
  padding-top: 10px;
  margin-top: 8px;
}
.review p {
  margin: 0 0 8px;
}
.parallel {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 10px;
}
.parallel .q-btn {
  min-width: 36px;
  border: 1px solid var(--line);
}
.parallel [aria-pressed='true'] {
  border-color: var(--link);
  background: var(--tint);
}
.updates .update-row small {
  font-size: 13px;
  letter-spacing: normal;
  text-transform: none;
  font-weight: 400;
}
.update-row code {
  color: var(--muted);
  font-size: 12px;
}
.update-row > div:first-child {
  min-width: 0;
  flex: 1 1 130px;
}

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
