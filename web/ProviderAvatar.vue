<script setup>
import { HdAvatar } from '@etesian-design/vue'
defineProps({
  tool: { type: String, required: true },
  size: { type: Number, default: 36 },
})
const colors = {
  Codex: '#067abd',
  'Claude Code': '#bd5436',
  Hermes: '#7851b6',
  Shell: '#465a70',
}
</script>
<template>
  <HdAvatar
    aria-hidden="true"
    :name="tool"
    :size="size"
    :color="colors[tool] || '#436990'"
  />
</template>
