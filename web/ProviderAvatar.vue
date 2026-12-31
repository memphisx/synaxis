<script setup>
import { HdAppArt, HdSquircle } from '@etesian-design/vue'
import claude from './marks/claude.svg'
import codex from './marks/codex.svg'
import hermes from './marks/hermes.png'
defineProps({
  tool: { type: String, required: true },
  size: { type: Number, default: 36 },
})
const marks = {
  Codex: { src: codex, color: '#096fb9' },
  'Claude Code': { src: claude, color: '#bb4b2a' },
  Hermes: { src: hermes, color: '#7550ac' },
}
</script>
<template>
  <HdSquircle
    class="provider-mark"
    aria-hidden="true"
    :size="size"
    :color="marks[tool]?.color || '#465a70'"
    lighting="lit"
  >
    <img v-if="marks[tool]" :src="marks[tool].src" alt="" draggable="false" />
    <HdAppArt
      v-else
      :name="tool === 'Shell' ? 'terminal' : 'chat'"
      :size="size"
    />
  </HdSquircle>
</template>
<style scoped>
.provider-mark {
  display: grid;
  place-items: center;
  flex: none;
}
.provider-mark img {
  display: block;
  width: 66%;
  height: 66%;
  object-fit: contain;
  filter: brightness(0) invert(1);
}
</style>
