<script setup>
import { ref, computed, watch, nextTick } from 'vue'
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
const oversized = computed(
  () => new TextEncoder().encode(description.value).length > 4096,
)
const pending = computed(
  () =>
    tasks.value.filter((t) =>
      ['pending', 'review', 'question'].includes(t.Status),
    ).length,
)
const panel = ref(),
  source = ref(null),
  destination = ref(''),
  harness = ref(''),
  profile = ref('default'),
  notes = ref(''),
  failuresOnly = ref(true)
const candidates = computed(() =>
  clients.value.filter(
    (c) =>
      c !== source.value?.name &&
      props.nodes[c]?.Online &&
      props.nodes[c].TaskTools?.length,
  ),
)
const available = computed(() =>
  (props.nodes[destination.value]?.TaskTools || []).filter(
    (t) => t !== 'Shell',
  ),
)
watch(destination, () => (harness.value = available.value[0] || ''))
const running = computed(
  () =>
    props.nodes[source.value?.name]?.Online &&
    props.nodes[source.value?.name]?.Sessions?.some(
      (s) => s.ID === source.value.id && s.Status === 'running',
    ),
)
const existing = computed(() =>
  tasks.value.find(
    (t) =>
      t.Supervisor &&
      t.Supervisor.Source === source.value?.name &&
      t.Supervisor.Session === source.value?.id &&
      t.Status !== 'cancelled',
  ),
)
async function configure(name, id) {
  source.value = { name, id }
  open.value = true
  await refresh()
  destination.value = candidates.value[0] || ''
  harness.value = available.value[0] || ''
  notes.value = ''
  profile.value = 'default'
  failuresOnly.value = true
  await nextTick()
  panel.value?.scrollIntoView()
}
defineExpose({ configure })
async function supervise() {
  busy.value = true
  try {
    const response = await fetch('/api', {
      method: 'POST',
      headers: {
        Authorization: 'Bearer ' + props.operatorKey,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        Action: 'supervise',
        Node: source.value.name,
        ID: source.value.id,
        Supervisor: {
          Destination: destination.value,
          Tool: harness.value,
          Profile: profile.value,
          Notes: notes.value,
          FailuresOnly: failuresOnly.value,
        },
      }),
    })
    if (!response.ok)
      throw Error(
        'Unable to start supervision. Check the source session and destination.',
      )
    source.value = null
    Notify.create('Supervisor scheduled')
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
function followUp(task) {
  to.value = clients.value.includes(task.Supervisor.Source)
    ? task.Supervisor.Source
    : task.To
  description.value = task.Result
  if (new TextEncoder().encode(task.Result).length > 4096)
    Notify.create('Shorten the review to 4096 bytes before assigning it.')
  panel.value?.scrollIntoView()
}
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
    const initial = !revision
    revision = data.Revision
    if (!initial) {
      const previous = new Map(
        tasks.value.map((task) => [task.ID, task.Status]),
      )
      for (const t of data.Tasks) {
        if (t.Status === previous.get(t.ID)) continue
        if (t.Status === 'question') Notify.create(t.From + ' needs your input')
        if (!t.Supervisor) continue
        if (t.Status === 'review')
          Notify.create('Supervisor on ' + t.To + ' is ready for review')
        if (['interrupted', 'failed'].includes(t.Status))
          Notify.create('Supervisor on ' + t.To + ' · ' + t.Status)
      }
    }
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
            Result:
              Action === 'answer'
                ? results.value[ID]
                : Action === 'publish'
                  ? results.value[SessionID]
                  : undefined,
          },
    )
    if (Action === 'propose') description.value = ''
    if (SessionID) delete results.value[SessionID]
    if (ID) delete results.value[ID]
  } catch (e) {
    Notify.create(e.message)
  } finally {
    await refresh()
    busy.value = false
  }
}
</script>
<template>
  <section
    ref="panel"
    v-if="source || clients.length || tasks.length || error"
    class="delegations"
  >
    <q-btn
      flat
      no-caps
      :aria-expanded="open"
      :label="'Delegations · ' + pending + ' awaiting review'"
      @click="open = !open"
    />
    <p v-if="error" class="text-negative">{{ error }}</p>
    <template v-if="open">
      <div v-if="source" class="supervisor">
        <h2>Supervise {{ source.name }} · {{ source.id.slice(-8) }}</h2>
        <p v-if="existing">
          Supervisor on {{ existing.To }} · {{ existing.Status }}
        </p>
        <p v-else-if="!running">
          The source session is no longer online and running.
        </p>
        <p v-else-if="!candidates.length">
          Connect a different MCP-enabled client with a supported harness to run
          a supervisor.
        </p>
        <template v-else>
          <div class="assign">
            <q-select
              outlined
              dense
              v-model="destination"
              label="Supervisor client"
              :options="candidates"
            />
            <q-select
              outlined
              dense
              v-model="harness"
              label="Supervisor harness"
              :options="available"
            />
            <q-input
              outlined
              dense
              v-model="profile"
              label="Supervisor profile"
            />
          </div>
          <q-input
            outlined
            dense
            label="Optional context for the supervisor"
            v-model="notes"
            maxlength="2048"
            autogrow
          />
          <q-toggle
            v-model="failuresOnly"
            label="Only on failure or interruption"
          />
          <p>
            Start one run on {{ destination }}
            {{ failuresOnly ? 'after an abnormal stop' : 'after any stop' }}. It
            receives the source name, session ID, outcome and these notes. No
            transcript is shared. The selected profile can use tools and incur
            provider charges.
          </p>
          <q-btn
            color="primary"
            no-caps
            label="Schedule supervisor"
            :disable="
              busy ||
              !connected ||
              !candidates.includes(destination) ||
              !available.includes(harness) ||
              !profile
            "
            @click="supervise"
          />
        </template>
        <q-btn flat no-caps label="Close setup" @click="source = null" />
      </div>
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
          :error="oversized"
          error-message="Limit the task to 4096 bytes."
          hide-bottom-space
          v-model="description"
          autogrow
          maxlength="4096"
        />
        <q-btn
          type="submit"
          no-caps
          color="primary"
          label="Assign task"
          :disable="
            busy || !connected || !to || !description.trim() || oversized
          "
        />
      </form>
      <p>
        Approved tasks appear in the destination’s MCP inbox. Cancelling a task
        does not stop running processes.
      </p>
      <div class="task-list">
        <article v-for="task in tasks" :key="task.ID">
          <b v-if="task.Supervisor"
            >Supervisor · {{ task.Supervisor.Source }} /
            {{ task.Supervisor.Session.slice(-8) }} → {{ task.To }} ·
            {{ task.Supervisor.Tool }} / {{ task.Supervisor.Profile }}</b
          >
          <b v-else
            >{{ task.From || 'Operator' }} → {{ task.To || 'Operator' }}</b
          >
          · {{ task.Status }} · {{ new Date(task.Updated).toLocaleString() }}
          <p v-if="task.Supervisor && task.Status === 'watching'">
            {{
              task.Supervisor.FailuresOnly ? 'Abnormal stops only' : 'Any stop'
            }}
          </p>
          <p>{{ task.Description }}</p>
          <q-btn
            v-if="task.Supervisor && task.Status === 'completed'"
            flat
            no-caps
            label="Draft follow-up"
            @click="followUp(task)"
          />
          <p v-if="task.Result"><b>Result</b> {{ task.Result }}</p>
          <template v-if="task.Status === 'question'">
            <q-input
              outlined
              dense
              autogrow
              maxlength="8192"
              :label="'Reply to ' + task.From"
              v-model="results[task.ID]"
            />
            <q-btn
              no-caps
              color="primary"
              label="Send reply"
              :disable="busy || !connected || !results[task.ID]?.trim()"
              @click="change('answer', task.ID)"
            />
            <q-btn
              no-caps
              flat
              label="Decline"
              :disable="busy || !connected"
              @click="change('reject', task.ID)"
            />
          </template>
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
              :label="
                task.Supervisor
                  ? 'Private review summary'
                  : 'Summary to share with requester'
              "
              v-model="results[task.SessionID]"
              maxlength="8192"
            />
            <q-btn
              color="primary"
              no-caps
              :label="task.Supervisor ? 'Save review' : 'Publish result'"
              :disable="busy || !connected || !results[task.SessionID]?.trim()"
              @click="change('publish', task.ID, task.SessionID)"
            />
          </template>
          <q-btn
            v-if="
              !task.Supervisor &&
              ['failed', 'interrupted', 'review'].includes(task.Status)
            "
            flat
            no-caps
            label="Return to inbox"
            :disable="busy || !connected"
            @click="change('reopen', task.ID)"
          />
          <q-btn
            v-if="
              [
                'watching',
                'waiting',
                'ready',
                'claimed',
                'review',
                'failed',
                'interrupted',
              ].includes(task.Status)
            "
            flat
            no-caps
            :disable="busy || !connected"
            :label="task.Supervisor ? 'Cancel supervision' : 'Cancel task'"
            @click="change('cancel', task.ID)"
          />
        </article>
      </div>
    </template>
  </section>
</template>
<style scoped>
.supervisor {
  padding: 14px;
  background: var(--hd-c-bg);
  border-radius: 12px;
}
.supervisor h2 {
  font-size: 18px;
  line-height: 1.4;
  margin: 0 0 12px;
}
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
