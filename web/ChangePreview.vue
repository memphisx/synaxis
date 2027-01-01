<script setup>
import { computed, ref } from 'vue'
import { patchRows, hunkRange } from './review.js'
const props = defineProps({
  text: String,
  interactive: Boolean,
  restorable: Boolean,
})
const split = ref(false)
const rows = computed(() => patchRows(props.text, split.value))
defineEmits(['comment', 'restore'])
</script>
<template>
  <div v-if="interactive" class="row items-center justify-between">
    <span class="hint">Select a line to comment</span>
    <q-btn
      flat
      dense
      color="primary"
      no-caps
      :label="split ? 'Unified' : 'Side by side'"
      @click="split = !split"
    />
  </div>
  <div class="patch" :class="{ split, interactive }">
    <div v-for="(row, i) in rows" :key="i" class="patch-row">
      <button
        v-if="restorable && hunkRange(row[0]?.line)"
        class="cell meta"
        @click="$emit('restore', hunkRange(row[0].line))"
      >
        Restore this hunk
      </button>
      <template v-for="(cell, j) in row" :key="j">
        <button
          v-if="cell"
          class="cell"
          :class="cell.kind"
          :disabled="!interactive || cell.kind === 'meta'"
          @click="$emit('comment', cell)"
        >
          <span v-if="interactive && cell.kind !== 'meta'">{{
            cell.next || cell.old
          }}</span><code>{{ cell.line }}</code>
        </button>
        <div v-else />
      </template>
    </div>
  </div>
</template>
<style scoped>
.hint {
  font-size: 12px;
  color: var(--muted);
}
.cell code {
  min-width: 0;
  overflow-wrap: anywhere;
}

.patch {
  overflow: auto;
  max-height: 320px;
  font: 13px/1.55 monospace;
  background: #101923;
  color: #deebfa;
  padding: 6px;
  border-radius: 8px;
  text-align: left;
}
.interactive {
  max-height: 58dvh;
}
.patch-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.split .patch-row {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.cell {
  border: none;
  background: none;
  text-align: left;
  color: inherit;
  font: inherit;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  min-width: 0;
  display: flex;
  padding: 1px 5px;
  gap: 8px;
  opacity: 1 !important;
}
.cell span {
  min-width: 3ch;
  text-align: right;
  opacity: 0.68;
  user-select: none;
}
.cell:not(:disabled):hover {
  cursor: pointer;
  outline: 1px solid #68c3ff;
  outline-offset: -1px;
}
.meta {
  grid-column: 1/-1;
  color: #91c7ff;
}
.added {
  color: #94edbb;
  background: #164134;
}
.removed {
  color: #ffbaba;
  background: #472938;
}
</style>
