<script setup>
defineProps({
  cpu: Number,
  memory: Number,
  last: Boolean,
  terminalOnly: Boolean,
})
</script>
<template>
  <span class="run-vitals">
    <span v-if="terminalOnly">Terminal</span><span v-if="last">Last</span>
    <span
      >CPU <b>{{ Number.isFinite(cpu) ? cpu.toFixed(1) + '%' : '—' }}</b></span
    >
    <span
      >RAM
      <b>{{
        Number.isFinite(memory) ? Math.round(memory) + ' MiB' : '—'
      }}</b></span
    >
  </span>
</template>
<style scoped>
.run-vitals {
  display: inline-flex;
  gap: 4px 12px;
  align-items: center;
  flex-wrap: wrap;
  font: 500 12px/1.5 var(--hd-font-family-base, 'Open Sans', sans-serif);
  font-variant-numeric: tabular-nums;
}
.run-vitals > span {
  white-space: nowrap;
}
.run-vitals b {
  display: inline;
  font-weight: 600;
  font-size: 13px;
  color: inherit;
  margin: 0;
}
</style>
