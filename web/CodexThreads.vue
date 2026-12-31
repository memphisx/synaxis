<script setup>
import { computed } from 'vue'
import ProviderAvatar from './ProviderAvatar.vue'
import { copyText } from './copy.js'
const props = defineProps({
  inventory: Object,
  captions: Object,
  busy: Boolean,
  client: String,
})
defineEmits(['prepare'])
const states = {
  idle: 'Idle',
  active: 'Working',
  approval: 'Waiting for approval',
  input: 'Waiting for input',
  systemError: 'Provider error',
  loaded: 'Open',
}
const rows = computed(() =>
  (props.inventory.Threads || []).map((r, i) => {
    const { Title, Folder } = props.captions?.[r.Profile + '/' + r.ID] || {}
    const time = r.Updated
      ? new Date(r.Updated * 1000).toLocaleString(undefined, {
          month: 'short',
          day: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        })
      : ''
    return {
      ...r,
      heading: Title || Folder || 'Codex conversation ' + (i + 1),
      context: [Title && Folder, r.Profile, time].filter(Boolean).join(' · '),
    }
  }),
)
</script>
<template>
  <details class="codex-live">
    <summary>Codex on {{ client }} · {{ rows.length }} conversations</summary>
    <p v-if="inventory.Partial" role="status">
      Some conversations are still loading.
    </p>
    <article v-for="r in rows" :key="r.Profile + r.ID">
      <button
        class="thread-entry"
        :disabled="busy"
        @click="$emit('prepare', r)"
      >
        <ProviderAvatar tool="Codex" />
        <span
          ><b>{{ r.heading }}</b
          ><span class="sub">{{ r.context }}</span></span
        >
        <span
          class="state-pill"
          :class="{
            idle: r.State === 'idle',
            wait: ['approval', 'input', 'systemError'].includes(r.State),
          }"
          >{{ states[r.State] }}</span
        >
        <strong>{{ r.State === 'idle' ? 'Resume' : 'Open' }} →</strong>
      </button>
      <details class="identity">
        <summary :aria-label="'Details for ' + r.heading">•••</summary>
        <div>
          <code>{{ r.ID }}</code
          ><button @click="copyText(r.ID)">Copy ID</button>
        </div>
      </details>
    </article>
  </details>
</template>
<style scoped>
summary,
button {
  cursor: pointer;
  font: inherit;
}
summary {
  font-weight: 600;
  padding: 6px 0;
}
article {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  border-top: 1px solid var(--line);
}
button {
  background: none;
  color: var(--link);
  border: 0;
  padding: 10px;
}
.thread-entry {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto 96px;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 14px 4px;
  text-align: left;
  color: var(--ink);
  overflow-wrap: anywhere;
}
.thread-entry:hover {
  background: var(--tint);
  border-radius: 9px;
}
.sub {
  display: block;
  color: var(--muted);
  font-size: 13px;
}
strong {
  text-align: right;
  color: var(--link);
}
.identity summary {
  color: var(--muted);
  list-style: none;
  padding: 10px;
}
.identity[open] {
  grid-column: 1/-1;
  display: flex;
  flex-wrap: wrap;
}
.identity[open] div {
  overflow-wrap: anywhere;
}
@media (max-width: 760px) {
  .thread-entry {
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px;
  }
  .state-pill {
    grid-column: 2;
    justify-self: start;
  }
  .thread-entry strong {
    grid-column: 2;
    text-align: left;
  }
  .identity {
    align-self: start;
  }
}
</style>
