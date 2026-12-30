<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { fleetCounts, readFleetCounts } from './fleet.js'
const props = defineProps({ fleet: Object, connected: Boolean })
const storageKey = 'synaxis.offlineCounts'
const snapshot = ref(null)
const error = ref('')
function read() {
  try {
    snapshot.value = readFleetCounts(localStorage.getItem(storageKey))
  } catch {
    snapshot.value = null
  }
}
read()
function sync(event) {
  if (!event.key || event.key === storageKey) read()
}
onMounted(() => window.addEventListener('storage', sync))
onUnmounted(() => window.removeEventListener('storage', sync))
function update(save) {
  if (save && (!props.connected || !props.fleet)) return
  try {
    if (save)
      localStorage.setItem(storageKey, JSON.stringify(fleetCounts(props.fleet)))
    else localStorage.removeItem(storageKey)
    error.value = ''
    read()
  } catch {
    error.value =
      'Could not change the saved summary. Check browser storage permissions.'
  }
}
</script>
<template>
  <aside v-if="fleet || snapshot" aria-label="Offline summary">
    <small>OFFLINE SUMMARY</small>
    <p v-if="snapshot" role="status">
      Saved {{ new Date(snapshot.savedAt).toLocaleString() }} · Historical
      snapshot <br />{{ snapshot.online }} of {{ snapshot.clients }} clients
      online <br />{{ snapshot.running }} running sessions ·
      {{ snapshot.quiet }} quiet
    </p>
    <p v-if="fleet">
      Save these counts for offline viewing. Anyone using this browser can see
      them before signing in. Refresh the snapshot manually.
    </p>
    <div class="row items-center q-gutter-sm">
      <q-btn
        v-if="fleet"
        type="button"
        no-caps
        outline
        :disable="!connected"
        :label="snapshot ? 'Update offline summary' : 'Save offline summary'"
        @click="update(true)"
      />
      <q-btn
        v-if="snapshot"
        type="button"
        no-caps
        flat
        label="Delete offline summary"
        @click="update(false)"
      />
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </aside>
</template>
<style scoped>
aside {
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--hd-c-divider);
}
p {
  margin: 10px 0;
  line-height: 1.5;
}
</style>
