<script setup>
import { ref } from 'vue'
import { exportFile, Notify } from 'quasar'
import { apiFetch } from './access.js'
const props = defineProps({ token: String, nodes: Object, connected: Boolean })
const report = ref(null),
  busy = ref(false),
  error = ref('')
async function check() {
  busy.value = true
  report.value = null
  error.value = ''
  try {
    const res = await apiFetch('/auth/diagnostics', {
      cache: 'no-store',
      headers: { Authorization: 'Bearer ' + props.token },
      signal: AbortSignal.timeout(5000),
    })
    if (!res.ok) throw Error()
    const {
      Revision,
      Platform,
      Runtime,
      Storage,
      UptimeSeconds,
      HistoryLimit,
    } = await res.json()
    if (!Revision || !Storage) throw Error()
    const clients = Object.values(props.nodes || {})
    const online = clients.filter((n) => n.Online && props.connected)
    report.value = {
      Revision,
      Platform,
      Runtime,
      Storage,
      HistoryLimit,
      UptimeSeconds,
      Checked: new Date().toISOString(),
      Connected: props.connected,
      Clients: clients.length,
      Online: online.length,
      WriteErrors: online.filter(
        (n) =>
          n.HistoryError ||
          n.RecoveryError ||
          n.CapacityError ||
          n.Host?.TrendError,
      ).length,
      VersionDifferences: online.filter(
        (n) => n.ClientBuild && n.ClientBuild !== Revision,
      ).length,
    }
  } catch {
    error.value =
      'Check failed. Verify the control plane connection and storage, then retry.'
  } finally {
    busy.value = false
  }
}
function save() {
  if (
    exportFile(
      'synaxis-health.json',
      JSON.stringify(report.value, null, 2),
      'application/json',
    ) !== true
  )
    Notify.create('Download unavailable.')
}
</script>
<template>
  <section>
    <div>
      <h2>System health</h2>
      <p>
        Check the responding replica and connected clients. The report excludes
        client names and session content.
      </p>
    </div>
    <div>
      <q-btn
        outline
        dense
        no-caps
        color="primary"
        :loading="busy"
        label="Check health"
        @click="check"
      />
      <q-btn
        v-if="report"
        flat
        dense
        no-caps
        color="primary"
        label="Download report"
        @click="save"
      />
      <p v-if="error" role="alert">{{ error }}</p>
      <dl v-if="report" aria-live="polite">
        <dt>Checked</dt>
        <dd>{{ new Date(report.Checked).toLocaleTimeString() }}</dd>
        <dt>Replica</dt>
        <dd>
          {{ report.Platform }} · {{ report.Revision.slice(0, 12) }} ·
          {{ report.Runtime }}
        </dd>
        <dt>Uptime</dt>
        <dd>
          {{ Math.floor(report.UptimeSeconds / 3600) }}h
          {{ Math.floor(report.UptimeSeconds / 60) % 60 }}m
        </dd>
        <dt>Account storage</dt>
        <dd>{{ report.Storage }} · Read succeeded</dd>
        <template v-if="report.HistoryLimit">
          <dt>Session history</dt>
          <dd>{{ report.HistoryLimit }} per client</dd>
        </template>
        <dt>Clients</dt>
        <dd>
          {{
            report.Connected
              ? report.Online + ' of ' + report.Clients + ' online'
              : 'Dashboard disconnected'
          }}
        </dd>
        <template v-if="report.Online">
          <dt>Storage warnings</dt>
          <dd :class="{ 'text-negative': report.WriteErrors }">
            {{ report.WriteErrors }}
          </dd>
          <dt>Different build</dt>
          <dd>{{ report.VersionDifferences }}</dd>
        </template>
      </dl>
      <p v-if="report?.WriteErrors">
        Open Clients to inspect storage warnings. Check free space and write
        permissions.
      </p>
    </div>
  </section>
</template>
<style scoped>
dl {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 5px 16px;
  font-size: 13px;
  margin: 10px 0 0;
}
dt {
  color: var(--muted);
}
dd {
  margin: 0;
}
</style>
