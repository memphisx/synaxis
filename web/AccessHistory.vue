<script setup>
import { ref } from 'vue'
import { exportFile } from 'quasar'
import { apiFetch } from './access.js'
const props = defineProps({ token: String })
const rows = ref(null),
  busy = ref(false),
  error = ref(''),
  confirm = ref(false)
async function load(revoke = false) {
  busy.value = true
  error.value = ''
  try {
    const res = await apiFetch('/auth/access', {
      method: revoke ? 'POST' : 'GET',
      headers: {
        Authorization: 'Bearer ' + props.token,
        ...(revoke
          ? { 'X-Synaxis-Account': '1', 'X-Synaxis-Confirm': 'revoke-all' }
          : {}),
      },
      cache: 'no-store',
      signal: AbortSignal.timeout(8000),
    })
    if (!res.ok) throw Error()
    if (revoke) {
      location.reload()
      return
    }
    const data = await res.json()
    if (!Array.isArray(data)) throw Error()
    rows.value = data
  } catch {
    error.value = revoke
      ? 'Could not confirm sign-out. Check the connection before retrying.'
      : 'Access history unavailable. Check the connection and retry.'
  } finally {
    busy.value = false
  }
}
function download() {
  if (
    exportFile(
      'synaxis-access.json',
      JSON.stringify(rows.value, null, 2),
      'application/json',
    ) !== true
  )
    error.value = 'Download unavailable.'
}
</script>
<template>
  <section>
    <div>
      <h2>Account activity</h2>
      <p>
        The last 256 sign-in, access and pairing events across this
        installation. Times use your device’s time zone.
      </p>
    </div>
    <div>
      <div class="row items-center q-gutter-xs">
        <q-btn
          flat
          dense
          no-caps
          color="primary"
          :label="rows ? 'Refresh activity' : 'View activity'"
          :loading="busy && !confirm"
          :disable="busy"
          @click="load()"
        />
        <q-btn
          v-if="rows?.length"
          flat
          dense
          no-caps
          label="Export activity"
          @click="download"
        />
        <q-btn
          v-if="!confirm"
          flat
          dense
          no-caps
          label="Sign out all devices"
          :disable="busy"
          @click="confirm = true"
        />
      </div>
      <div v-if="confirm">
        <p>
          This signs everyone out, including you. Paired clients, API keys and
          Web Push subscriptions stay active.
        </p>
        <q-btn
          color="negative"
          flat
          dense
          no-caps
          label="Confirm sign-out"
          :loading="busy"
          @click="load(true)"
        />
        <q-btn
          flat
          dense
          no-caps
          label="Cancel"
          :disable="busy"
          @click="confirm = false"
        />
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="rows?.length === 0" role="status">
        No recorded account activity yet.
      </p>
      <ol
        v-else-if="rows?.length"
        aria-label="Recent account activity"
        tabindex="0"
      >
        <li v-for="(row, i) in rows" :key="i">
          <span>{{ row.Event }}</span>
          <time :datetime="row.At">{{
            new Date(row.At).toLocaleString()
          }}</time>
        </li>
      </ol>
    </div>
  </section>
</template>
<style scoped>
ol {
  padding: 0;
  margin: 8px 0 0;
  max-height: 20rem;
  overflow: auto;
}
li {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 2px 12px;
  border-top: 1px solid var(--line);
  padding: 7px 2px;
  font-size: 14px;
}
time {
  color: var(--muted);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
</style>
