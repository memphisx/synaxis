<script setup>
import { apiFetch } from './access.js'
import EmptyState from './EmptyState.vue'
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { copyText } from './copy.js'
const props = defineProps({ pair: Boolean, token: String, empty: Boolean })
const local = ref(true)
const panel = ref(props.pair ? 'pair' : '')
function toggle(value) {
  panel.value = panel.value === value ? '' : value
}
const install = ref(false)
const name = ref('desk'),
  rows = ref([]),
  error = ref(''),
  busy = ref(false),
  confirm = ref('')
const occupied = computed(() => rows.value.some((r) => r.Name === name.value))
const command = computed(() =>
  !occupied.value && /^[a-zA-Z0-9_-]{1,48}$/.test(name.value)
    ? 'synaxis ' +
      (install.value ? '-service install ' : '') +
      (local.value ? '' : '-local=false ') +
      '-client ' +
      name.value +
      ' -server ' +
      location.origin
    : '',
)
const pending = computed(() => rows.value.filter((r) => r.State === 'pending'))
const active = computed(() => rows.value.filter((r) => r.State === 'active'))
let timer, controller
async function refresh(action, row) {
  if (busy.value) return
  busy.value = true
  controller = new AbortController()
  const timeout = setTimeout(() => controller.abort(), 8000)
  try {
    const request = async (body) => {
      const response = await apiFetch('/auth/pairings', {
        method: body ? 'POST' : 'GET',
        cache: 'no-store',
        signal: controller.signal,
        headers: {
          Authorization: 'Bearer ' + props.token,
          'Content-Type': 'application/json',
        },
        body: body && JSON.stringify(body),
      })
      if (!response.ok)
        throw Error(
          response.status === 409
            ? 'Request changed or expired. Check the current list.'
            : 'Could not load or update client pairing. Check the connection and owner access.',
        )
      return response.json()
    }
    if (action) await request({ Action: action, ID: row.ID, Name: row.Name })
    rows.value = await request()
    error.value = ''
    if (action) {
      confirm.value = ''
      if (action === 'approve' || (action === 'revoke' && !active.value.length))
        panel.value = ''
    }
  } catch (e) {
    error.value = e.message
  } finally {
    clearTimeout(timeout)
    busy.value = false
  }
}
onMounted(() => {
  refresh()
  timer = setInterval(() => refresh(), 3000)
})
onUnmounted(() => {
  clearInterval(timer)
  controller?.abort()
})
</script>
<template>
  <div class="pairing-region" role="region" aria-label="Client pairing">
    <div class="pairing-head">
      <slot />
      <div v-if="!empty || panel || active.length" class="pair-buttons">
        <q-btn
          flat
          no-caps
          v-if="active.length"
          :aria-expanded="panel === 'manage'"
          @click="toggle('manage')"
          :label="'Paired clients (' + active.length + ')'"
        />
        <q-btn
          no-caps
          color="primary"
          label="Pair a client"
          :aria-expanded="panel === 'pair'"
          @click="toggle('pair')"
        />
      </div>
    </div>
    <EmptyState
      v-if="empty && !panel && !active.length"
      title="No clients yet"
      message="Pair a machine to manage its agents and sessions here."
      action="Pair a client"
      @create="toggle('pair')"
    />
    <section class="pair-form" v-if="panel === 'pair'">
      <h2>Connect a machine</h2>
      <p>
        Choose a unique name and run this command on the machine with Synaxis
        installed. Use an address reachable from that machine.
      </p>
      <q-input
        outlined
        dense
        v-model="name"
        label="New client name"
        maxlength="48"
        :error="!command"
        :error-message="
          occupied
            ? 'This name is in use or reserved. Choose another name for a new machine.'
            : 'Use letters, digits, hyphens or underscores.'
        "
      />
      <q-toggle v-model="install" label="Start at login on macOS or Linux" />
      <q-toggle v-model="local" label="Enable local run and attach" />
      <p v-if="local">
        Programs running as this user can start and interact with Synaxis
        harness terminals.
      </p>
      <p v-if="install">
        Run this as the user who owns the harness profiles. The installer waits
        for approval and starts the background service.
      </p>
      <code>{{ command }}</code>
      <q-btn
        flat
        no-caps
        label="Copy command"
        :disable="!command"
        @click="copyText(command)"
      />
      <p>
        Requests expire after five minutes. On HTTP, use a trusted private
        network.
      </p>
    </section>
    <p v-if="error" role="alert">{{ error }}</p>
    <section v-if="pending.length" aria-live="polite">
      <h3>Pairing requests</h3>
      <p>
        Approve only if the name and code match the terminal on your machine.
        The client can report sessions and receive commands.
      </p>
      <article v-for="r in pending" :key="r.ID">
        <b>{{ r.Name }}</b> · <code>{{ r.ID.slice(0, 8) }}</code> · expires
        {{ new Date(r.Expires).toLocaleTimeString() }}
        <q-btn
          no-caps
          color="primary"
          :disable="busy"
          :label="'Approve ' + r.Name"
          @click="refresh('approve', r)"
        />
        <q-btn
          flat
          no-caps
          :disable="busy"
          :label="'Reject ' + r.Name"
          @click="refresh('reject', r)"
        />
      </article>
    </section>
    <section v-if="active.length && panel === 'manage'">
      <h2>Manage access</h2>
      <article v-for="r in active" :key="r.ID">
        <b>{{ r.Name }}</b>
        <template v-if="confirm === r.ID">
          <p>
            Revocation blocks future communication. Processes already running
            may continue. This name stays reserved.
          </p>
          <q-btn flat no-caps label="Cancel" @click="confirm = ''" />
          <q-btn
            no-caps
            color="negative"
            :disable="busy"
            :label="'Confirm revoke ' + r.Name"
            @click="refresh('revoke', r)"
          />
        </template>
        <q-btn
          v-else
          flat
          no-caps
          :label="'Revoke ' + r.Name"
          @click="confirm = r.ID"
        />
      </article>
    </section>
  </div>
</template>
<style scoped>
.pairing-region {
  grid-column: 1/-1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.pairing-head,
.pair-buttons {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.pairing-region section {
  margin-top: 20px;
}
h2 {
  margin: 0 0 14px;
}
code {
  font-size: 14px;
  user-select: all;
}
.pair-form code {
  display: block;
  background: var(--canvas);
  padding: 14px;
  border-radius: 10px;
  margin-top: 12px;
}
.pair-buttons {
  gap: 6px;
}
@media (max-width: 600px) {
  .pair-buttons {
    width: 100%;
  }
}
article {
  padding: 10px 0;
}
article .q-btn {
  margin: 4px;
}
</style>
