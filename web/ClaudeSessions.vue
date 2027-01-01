<script setup>
import { ref, onUnmounted, onMounted } from 'vue'
const props = defineProps({
  api: Function,
  profile: String,
  client: String,
  mode: String,
})
const emit = defineEmits(['select'])
const rows = ref([]),
  busy = ref(false),
  error = ref('')
let closed = false
onUnmounted(() => (closed = true))
async function load() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  rows.value = []
  try {
    const request = Array.from(
      crypto.getRandomValues(new Uint8Array(16)),
      (v) => v.toString(16).padStart(2, '0'),
    ).join('')
    const cmd = {
      Action: 'claude-list',
      Node: props.client,
      ID: props.profile,
      Profile: props.profile,
      RequestID: request,
    }
    await props.api(cmd)
    for (let i = 0; i < 32 && !closed; i++) {
      await new Promise((r) => setTimeout(r, 300))
      if (closed) return
      const raw = await props.api({ ...cmd, Operation: 'poll' })
      if (!raw) continue
      const page = JSON.parse(raw)
      if (page.Missing || page.Request !== request) throw Error()
      rows.value = JSON.parse(
        new TextDecoder().decode(
          Uint8Array.from(atob(page.Data), (c) => c.charCodeAt(0)),
        ),
      )
      return
    }
    throw Error()
  } catch {
    error.value =
      'Session list unavailable. Check Claude Code supports agents --json, or enter an ID below.'
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>
<template>
  <section class="claude-list">
    <div class="row items-center justify-between">
      <strong>Claude Code · {{ profile }}</strong
      ><q-btn
        no-caps
        flat
        dense
        label="Refresh"
        :loading="busy"
        @click="load"
      />
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="!busy && !rows.length">No sessions found for this profile.</p>
    <div v-for="(item, i) in rows" :key="i" class="entry">
      <div>
        <b>{{ item.Name || item.Cwd || 'Claude session' }}</b>
        <small>{{
          [
            item.Name && item.Cwd,
            item.State || item.Kind,
            item.ID || item.SessionID?.slice(0, 8),
          ]
            .filter(Boolean)
            .join(' · ')
        }}</small>
      </div>
      <q-btn
        v-if="mode === 'attach' && item.ID"
        no-caps
        flat
        color="primary"
        label="Select"
        @click="emit('select', item.ID)"
      />
      <q-btn
        v-else-if="
          mode === 'resume' &&
          item.SessionID &&
          !['working', 'blocked'].includes(item.State) &&
          item.Kind !== 'interactive'
        "
        no-caps
        flat
        color="primary"
        label="Select"
        @click="emit('select', item.SessionID)"
      />
      <small v-else>{{
        item.Kind === 'interactive'
          ? 'Foreground session'
          : mode === 'resume'
            ? 'Use Attach'
            : 'ID unavailable'
      }}</small>
    </div>
  </section>
</template>
<style scoped>
.claude-list {
  max-height: 260px;
  overflow: auto;
}
.entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  border-top: 1px solid var(--line);
  padding: 6px 0;
  gap: 10px;
  overflow-wrap: anywhere;
}
small {
  display: block;
  color: var(--muted);
}
</style>
