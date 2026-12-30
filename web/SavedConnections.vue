<script setup>
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { connectionOrigin, readConnections } from './connections.js'
const current = location.origin
const storage = 'synaxis.connections'
const entries = ref([])
const address = ref('')
const error = ref('')
const origin = computed(() => connectionOrigin(address.value))
const problem = computed(() => {
  if (entries.value.length >= 12)
    return 'Remove a saved address to add another.'
  if (!address.value) return ''
  if (!origin.value)
    return 'Enter a complete HTTP or HTTPS address without credentials, paths or parameters.'
  if (entries.value.includes(origin.value))
    return 'This address is already saved.'
  return ''
})
function refresh() {
  try {
    entries.value = readConnections(localStorage.getItem(storage))
  } catch {
    error.value = 'Browser storage is unavailable.'
  }
}
refresh()
function sync(event) {
  if (!event.key || event.key === storage) refresh()
}
onMounted(() => window.addEventListener('storage', sync))
onUnmounted(() => window.removeEventListener('storage', sync))
function change(remove) {
  refresh()
  if (!remove && (problem.value || !origin.value)) return
  const next = remove
    ? entries.value.filter((item) => item !== remove)
    : [...entries.value, origin.value]
  try {
    localStorage.setItem(storage, JSON.stringify(next))
    entries.value = next
    if (!remove) address.value = ''
    error.value = ''
  } catch {
    error.value = 'Unable to save changes in this browser.'
  }
}
</script>
<template>
  <details class="saved">
    <summary>Saved connections</summary>
    <p>Current server · {{ current }}</p>
    <p>
      Addresses are visible before sign-in on this browser. Open a trusted
      server and enter its operator key there.
    </p>
    <ul v-if="entries.length">
      <li v-for="url in entries" :key="url">
        <span v-if="url === current">{{ url }} · Current</span>
        <a v-else :href="url" rel="noreferrer">{{ url }}</a>
        <q-btn
          flat
          no-caps
          type="button"
          :aria-label="'Remove ' + url"
          label="Remove"
          @click="change(url)"
        />
      </li>
    </ul>
    <q-input
      dense
      outlined
      type="url"
      autocomplete="off"
      autocapitalize="off"
      spellcheck="false"
      v-model="address"
      label="Control plane URL"
      placeholder="http://server.local:8080"
      @keydown.enter.stop.prevent="change()"
    />
    <p v-if="problem" role="status">{{ problem }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <q-btn
      type="button"
      outline
      no-caps
      class="q-mt-sm"
      :disable="!!problem || !origin"
      label="Save address"
      @click="change()"
    />
  </details>
</template>
<style scoped>
.saved {
  margin-top: 16px;
  overflow-wrap: anywhere;
}
summary,
a {
  color: var(--hd-c-link);
  cursor: pointer;
}
p {
  margin: 10px 0;
}
ul {
  padding: 0;
}
li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border-top: 1px solid var(--hd-c-divider);
}
li a {
  padding-block: 12px;
}
</style>
