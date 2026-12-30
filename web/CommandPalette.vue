<script setup>
import { computed, ref, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { links } from './WorkspaceNav.vue'
const props = defineProps({ nodes: Object, flows: Array, projects: Array })
const emit = defineEmits(['select'])
const dialog = ref(),
  input = ref(),
  query = ref(''),
  active = ref(0),
  visible = ref(false)
const items = computed(() => {
  if (!visible.value) return []
  const options = links.map(([label]) => ({ kind: 'Page', label }))
  for (const flow of props.flows || [])
    options.push({ kind: 'Workflow', label: flow.Name, id: flow.ID })
  for (const project of props.projects || [])
    options.push({ kind: 'Project', label: project.Name, id: project.ID })
  for (const n of Object.values(props.nodes)) {
    options.push({ kind: 'Client', label: n.Name, client: n.Name })
    for (const s of n.Sessions || []) {
      const meta = n.Labels?.[s.ID]
      options.push({
        kind: 'Session',
        label: [meta?.Title, n.Name, s.Tool, s.Profile, s.ID.slice(-4)]
          .filter(Boolean)
          .join(' · '),
        client: n.Name,
        id: s.ID,
        tags: meta?.Tags,
      })
    }
  }
  const words = query.value.toLowerCase().trim().split(/\s+/)
  return options.filter((o) => {
    const text = [o.kind, o.label, o.id, ...(o.tags || [])]
      .join(' ')
      .toLowerCase()
    return words.every((w) => text.includes(w))
  })
})
watch(query, () => move(0))
watch(
  () => items.value.length,
  (n) => {
    if (active.value >= n) active.value = 0
  },
)
async function move(i) {
  const n = items.value.length
  active.value = n ? (i + n) % n : 0
  await nextTick()
  dialog.value
    ?.querySelector('[aria-selected=true]')
    ?.scrollIntoView({ block: 'nearest' })
}
function open() {
  visible.value = true
  query.value = ''
  dialog.value.showModal()
  input.value.focus()
  move(0)
}
function choose(item) {
  if (!item) return
  dialog.value.close()
  emit('select', item)
}
function shortcut(e) {
  if (
    e.isComposing ||
    e.altKey ||
    e.shiftKey ||
    !(e.ctrlKey || e.metaKey) ||
    e.key.toLowerCase() !== 'k'
  )
    return
  if (e.target.closest?.('.xterm') && !e.metaKey) return
  e.preventDefault()
  if (!e.repeat) dialog.value.open ? dialog.value.close() : open()
}
onMounted(() => window.addEventListener('keydown', shortcut, true))
onUnmounted(() => window.removeEventListener('keydown', shortcut, true))
</script>
<template>
  <q-btn
    flat
    dense
    no-caps
    label="Search"
    title="Search workspace (Ctrl or ⌘ K)"
    aria-haspopup="dialog"
    @click="open"
  />
  <dialog ref="dialog" aria-label="Search workspace" @close="visible = false">
    <div class="bar">
      <input
        ref="input"
        v-model="query"
        type="text"
        role="combobox"
        aria-label="Search workspace"
        aria-autocomplete="list"
        aria-expanded="true"
        aria-controls="destinations"
        :aria-activedescendant="
          items.length ? 'destination-' + active : undefined
        "
        placeholder="Search workspace"
        autocomplete="off"
        @keydown.down.prevent="move(active + 1)"
        @keydown.up.prevent="move(active - 1)"
        @keydown.enter.prevent="!$event.isComposing && choose(items[active])"
      />
      <q-btn flat dense no-caps label="Close" @click="dialog.close()" />
    </div>
    <div id="destinations" role="listbox" aria-label="Destinations">
      <div
        v-for="(item, i) in items"
        :id="'destination-' + i"
        :key="JSON.stringify([item.kind, item.client, item.id, item.label])"
        role="option"
        :aria-selected="active === i"
        @click="choose(item)"
      >
        <span>{{ item.kind }}</span
        >{{ item.label }}
      </div>
    </div>
    <p v-if="!items.length" role="status">
      No matches. Try a client name, project or session tag.
    </p>
    <footer>↑ ↓ Navigate · Enter Open · Esc Close</footer>
  </dialog>
</template>
<style scoped>
dialog {
  width: min(580px, 94vw);
  padding: 12px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 16px;
  color: var(--hd-c-fg);
  background: var(--hd-c-surface);
  box-shadow: 0 20px 80px #10192338;
}
dialog::backdrop {
  background: #0a1b3066;
}
.bar {
  display: flex;
  gap: 12px;
  align-items: center;
  margin-bottom: 10px;
}
input {
  font: inherit;
  font-size: 16px;
  flex: 1;
  min-width: 0;
  padding: 12px;
  border-radius: 9px;
  border: 1px solid var(--hd-c-divider);
  background: var(--hd-c-bg);
  color: inherit;
  outline-color: var(--hd-c-link);
}
[role='listbox'] {
  max-height: 52dvh;
  overflow: auto;
}
[role='option'] {
  display: grid;
  grid-template-columns: 86px 1fr;
  align-items: center;
  padding: 12px;
  border-radius: 9px;
  cursor: pointer;
  overflow-wrap: anywhere;
}
[role='option']:hover,
[aria-selected='true'] {
  background: var(--hd-c-pressed);
}
[aria-selected='true'] {
  box-shadow: inset 3px 0 var(--hd-c-link);
}
span,
footer {
  font-size: 13px;
  color: var(--hd-c-link);
}
footer {
  padding: 12px 8px 2px;
}
</style>
