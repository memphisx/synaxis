<script setup>
defineProps({
  title: String,
  message: String,
  action: String,
  disabled: Boolean,
})
defineEmits(['create'])
</script>
<template>
  <div class="empty-state">
    <strong>{{ title }}</strong>
    <span>{{ message }}</span>
    <q-btn
      v-if="action"
      color="primary"
      no-caps
      :label="action"
      :disable="disabled"
      @click="$emit('create')"
    />
  </div>
</template>
<style scoped>
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  text-align: center;
  min-height: clamp(220px, 72dvh, calc(100dvh - 100px));
  grid-column: 1/-1;
}
.empty-state strong {
  font-size: 19px;
  line-height: 1.4;
}
.empty-state span {
  max-width: 42ch;
  opacity: 0.78;
  line-height: 1.5;
}
.empty-state .q-btn {
  margin-top: 10px;
}
</style>
