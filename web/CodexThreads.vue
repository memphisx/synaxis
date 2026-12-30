<script setup>
import { computed } from 'vue'
import { copyText } from './copy.js'
const props = defineProps({ inventory: Object })
defineEmits(['prepare'])
const rows = computed(() => props.inventory.Threads || [])
const labels = {
  idle: 'Idle',
  active: 'Working',
  approval: 'Waiting for approval',
  input: 'Waiting for input',
  systemError: 'Provider error',
  loaded: 'Loaded',
}
</script>
<template>
  <details class="codex-live">
    <summary>
      Codex · {{ rows.length }} loaded
      <span v-if="rows.length">
        · {{ rows.filter((t) => t.State === 'active').length }} working</span
      >
    </summary>
    <p>
      Shared daemon on this client. Select an idle conversation to prepare a
      resume, or use the provider browser for live sessions.
    </p>
    <p v-if="inventory.Partial" role="status">
      Some Codex session details are unavailable. The client will retry
      automatically.
    </p>
    <article v-for="r in rows" :key="r.Profile + r.ID">
      <div>
        <strong>{{ r.Profile }} · {{ r.ID.slice(-8) }}</strong>
        <div>
          {{ labels[r.State] || 'Loaded'
          }}<span v-if="r.Updated">
            · Updated {{ new Date(r.Updated * 1000).toLocaleString() }}</span
          >
        </div>
      </div>
      <div>
        <q-btn dense flat no-caps label="Copy ID" @click="copyText(r.ID)" />
        <q-btn
          dense
          flat
          no-caps
          color="primary"
          :label="r.State === 'idle' ? 'Prepare resume' : 'Browse in Codex'"
          @click="$emit('prepare', r)"
        />
      </div>
    </article>
  </details>
</template>
<style scoped>
.codex-live {
  margin-bottom: 12px;
  overflow-wrap: anywhere;
}
summary {
  cursor: pointer;
  color: var(--hd-c-link);
  font-weight: 600;
  padding: 8px 0;
}
article {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  padding: 8px 0;
  border-top: 1px solid color-mix(in srgb, currentColor 15%, transparent);
}
article div div,
p {
  font-size: 13px;
}
</style>
