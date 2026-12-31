<script setup>
import { HdAppArt, HdSquircle } from '@etesian-design/vue'
defineProps({
  art: { type: String, default: 'monitor' },
  size: { type: Number, default: 42 },
  color: { type: String, default: '#1984a5' },
})
</script>
<template>
  <HdSquircle :size="size" :color="color" lighting="lit" aria-hidden="true">
    <HdAppArt :name="art" :size="size" :color="color" />
  </HdSquircle>
</template>
