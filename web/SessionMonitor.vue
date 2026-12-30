<script setup>
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { Terminal } from '@xterm/xterm'
const props = defineProps({
  nodes: Object,
  connected: Boolean,
  client: String,
  session: String,
})
const choices = computed(() =>
  Object.values(props.nodes).flatMap((n) =>
    (n.Sessions || [])
      .filter((s) => n.Name !== props.client || s.ID !== props.session)
      .map((s) => ({
        label: [
          n.Name,
          n.Labels?.[s.ID]?.Title || s.Tool,
          s.Profile,
          s.ID.slice(-6),
        ].join(' · '),
        value: JSON.stringify([n.Name, s.ID]),
        session: s,
        online: props.connected && n.Online,
      })),
  ),
)
const selection = ref('')
const current = computed(() =>
  choices.value.find((o) => o.value === selection.value),
)
const screen = ref()
let terminal, offset
function dispose() {
  terminal?.dispose()
  terminal = null
}
onBeforeUnmount(dispose)
watch(
  [selection, () => current.value?.session],
  ([value, s], [prior]) => {
    if (!s || value !== prior) dispose()
    if (!s) return
    const cols = s.Columns >= 24 && s.Columns <= 240 ? s.Columns : 100
    if (!terminal) {
      terminal = new Terminal({
        disableStdin: true,
        cols,
        rows: 30,
        fontSize: 13,
        theme: { background: '#101923', foreground: '#e0e8ef' },
      })
      terminal.open(screen.value)
      offset = s.Offset
    }
    if (terminal.cols !== cols) terminal.resize(cols, 30)
    if (offset < s.Offset || offset > s.Offset + s.Output.length) {
      terminal.reset()
      offset = s.Offset
    }
    const chunk = s.Output.slice(offset - s.Offset)
    if (chunk) terminal.write(Uint8Array.from(chunk, (c) => c.charCodeAt(0)))
    offset = s.Offset + s.Output.length
  },
  { flush: 'post' },
)
</script>
<template>
  <aside aria-label="Read-only monitor">
    <small>READ ONLY · TERMINAL</small>
    <q-select
      v-if="choices.length"
      dense
      outlined
      label="Monitor session"
      emit-value
      :options="choices"
      :display-value="current?.label || ''"
      v-model="selection"
    />
    <p v-if="!choices.length">No other sessions are available.</p>
    <p v-else-if="selection && !current">Select another session to monitor.</p>
    <p v-else-if="current">
      {{
        current.online
          ? current.session.Status
          : 'Offline · last reported output'
      }}
    </p>
    <div ref="screen" class="console" v-show="current"></div>
  </aside>
</template>
<style scoped>
aside {
  min-width: 0;
  padding: 18px;
  border-inline-start: 1px solid var(--hd-c-divider);
  overflow-wrap: anywhere;
}
.q-select {
  margin: 8px 0;
}
</style>
