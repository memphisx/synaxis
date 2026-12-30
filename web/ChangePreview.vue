<script setup>
defineProps({ text: String })
</script>
<template>
  <pre
    class="patch"
  ><span v-for="(line,i) in text.split('\n')" :key="i" :class="{added:line.startsWith('+'),removed:line.startsWith('-')}">{{line+'\n'}}</span></pre>
</template>
<style scoped>
.patch {
  overflow: auto;
  max-height: 320px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 13px;
  background: #101923;
  color: #deebfa;
  padding: 12px;
  border-radius: 8px;
}
.added {
  color: #94edbb;
}
.removed {
  color: #ffaaa3;
}
</style>
