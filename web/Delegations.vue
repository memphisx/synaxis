<script setup>
import { ref, computed, watch } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  operatorKey: String,
  connected: Boolean,
  nodes: Object,
})
const emit = defineEmits(['inspect'])
const results = ref({})
const tasks = ref([]),
  clients = ref([]),
  to = ref(''),
  description = ref(''),
  open = ref(false),
  error = ref(''),
  busy = ref(false)
const pending = computed(
  () => tasks.value.filter((t) => t.Status === 'pending').length,
)
async function request(body, signal) {
  const response = await fetch('/tasks', {
    method: 'POST',
    headers: {
      Authorization: 'Bearer ' + props.operatorKey,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
    signal,
  })
  if (!response.ok)
    throw Error(
      response.status === 409
        ? 'Task changed or board full. Refresh and try again.'
        : 'Unable to update delegations.',
    )
  return response.status === 204 ? null : response.json()
}
let last = 0,
  revision = ''
async function refresh(signal) {
  const seq = ++last
  try {
    const data = await request({ Action: 'list', Revision: revision }, signal)
    if (seq !== last || signal?.aborted) return
    error.value = ''
    if (!data) return
    revision = data.Revision
    clients.value = data.Clients
    tasks.value = data.Tasks
  } catch (e) {
    if (!signal?.aborted) error.value = e.message
  }
}
watch(
  () => props.connected,
  (active, _, cleanup) => {
    if (!active) return
    const controller = new AbortController()
    let timer
    async function poll() {
      await refresh(controller.signal)
      if (!controller.signal.aborted) timer = setTimeout(poll, 5000)
    }
    poll()
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
  },
  { immediate: true },
)
async function change(Action, ID, SessionID) {
  busy.value = true
  try {
    await request(
      Action === 'propose'
        ? { Action, To: to.value, Description: description.value }
        : {
            Action,
            ID,
            SessionID,
            Result: Action === 'publish' ? results.value[SessionID] : undefined,
          },
    )
    if (Action === 'propose') description.value = ''
    if (SessionID) delete results.value[SessionID]
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
</script>
<template>
  <section v-if="clients.length || tasks.length || error" class="delegations">
    <q-btn
      flat
      no-caps
      :aria-expanded="open"
      :label="'Delegations · ' + pending + ' awaiting review'"
      @click="open = !open"
    />
    <p v-if="error" class="text-negative">{{ error }}</p>
    <template v-if="open">
      <form
        class="assign"
        v-if="clients.length"
        @submit.prevent="change('propose')"
      >
        <q-select
          outlined
          dense
          label="Destination"
          v-model="to"
          :options="clients"
        />
        <q-input
          outlined
          dense
          label="Task description"
          v-model="description"
          autogrow
          maxlength="4096"
        />
        <q-btn
          type="submit"
          no-caps
          color="primary"
          label="Assign task"
          :disable="busy || !connected || !to || !description.trim()"
        />
      </form>
      <p>
        Approved tasks appear in the destination’s MCP inbox. Cancelling a task
        does not stop running processes.
      </p>
      <div class="task-list">
        <article v-for="task in tasks" :key="task.ID">
          <b>{{ task.From || 'Operator' }} → {{ task.To }}</b> ·
          {{ task.Status }} · {{ new Date(task.Updated).toLocaleString() }}
          <p>{{ task.Description }}</p>
          <p v-if="task.Result"><b>Result</b> {{ task.Result }}</p>
          <template v-if="task.Status === 'pending'">
            <q-btn
              color="primary"
              no-caps
              :disable="busy || !connected"
              label="Approve"
              @click="change('approve', task.ID)"
            />
            <q-btn
              flat
              no-caps
              :disable="busy || !connected"
              label="Reject"
              @click="change('reject', task.ID)"
            />
          </template>
          <q-btn
            v-if="task.Status === 'ready'"
            no-caps
            color="primary"
            label="Configure run"
            :disable="
              busy ||
              !connected ||
              !nodes[task.To]?.Online ||
              !nodes[task.To]?.TaskTools?.length
            "
            @click="emit('inspect', task, true)"
          />
          <q-btn
            v-if="
              task.SessionID &&
              nodes[task.To]?.Sessions?.some((s) => s.ID === task.SessionID)
            "
            no-caps
            flat
            label="View session"
            @click="emit('inspect', task, false)"
          />
          <template v-if="task.Status === 'review'">
            <q-input
              outlined
              dense
              autogrow
              label="Summary to share with requester"
              v-model="results[task.SessionID]"
              maxlength="8192"
            />
            <q-btn
              color="primary"
              no-caps
              label="Publish result"
              :disable="busy || !connected || !results[task.SessionID]?.trim()"
              @click="change('publish', task.ID, task.SessionID)"
            />
          </template>
          <q-btn
            v-if="['failed', 'interrupted', 'review'].includes(task.Status)"
            flat
            no-caps
            label="Return to inbox"
            :disable="busy || !connected"
            @click="change('reopen', task.ID)"
          />
          <q-btn
            v-if="
              ['ready', 'claimed', 'review', 'failed', 'interrupted'].includes(
                task.Status,
              )
            "
            flat
            no-caps
            :disable="busy || !connected"
            label="Cancel task"
            @click="change('cancel', task.ID)"
          />
        </article>
      </div>
    </template>
  </section>
</template>
<style scoped>
.delegations {
  grid-column: 1/-1;
  min-width: 0;
}
.assign {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin: 16px 0;
  padding: 0;
  border: 0;
  width: auto;
}
.assign .q-field {
  flex: 1 1 170px;
}
.task-list {
  max-height: 440px;
  overflow: auto;
}
article {
  padding: 16px 0;
  border-top: 1px solid var(--hd-c-divider);
}
article p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  margin: 8px 0;
}
</style>
