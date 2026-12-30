<script setup>
import { computed, ref } from 'vue'
const props = defineProps({ limits: Object, mode: String, online: Boolean })
const emit = defineEmits(['adjust'])
const field = ref('cpu'),
  value = ref('')
const valid = computed(
  () =>
    /^(0|[1-9][0-9]*)$/.test(value.value) &&
    Number(value.value) <= (field.value === 'cpu' ? 102400 : 16777216),
)
function select(metric) {
  field.value = metric
  value.value = String(
    (metric === 'cpu' ? props.limits?.CPUPercent : props.limits?.MemoryMiB) ||
      0,
  )
}
</script>
<template>
  <details @toggle="$event.target.open && select(field)">
    <summary>Adjust limits</summary>
    <div class="row">
      <q-btn
        v-for="[key, label] in [
          ['cpu', 'CPU'],
          ['memory', 'Memory'],
        ]"
        :key="key"
        :label="label"
        no-caps
        dense
        flat
        :color="key === field ? 'primary' : undefined"
        :aria-pressed="field === key"
        @click="select(key)"
      />
    </div>
    <q-input
      outlined
      dense
      :label="field === 'cpu' ? 'CPU (%)' : 'Memory (MiB)'"
      inputmode="numeric"
      v-model="value"
    />
    <p class="text-caption">
      Zero removes this limit.
      {{
        mode === 'watchdog'
          ? 'Repeated threshold violations stop the session.'
          : 'Lowering a kernel memory limit can terminate processes.'
      }}
    </p>
    <q-btn
      color="primary"
      no-caps
      label="Apply limit"
      :disable="!online || !valid"
      @click="emit('adjust', field, Number(value))"
    />
  </details>
</template>
<style scoped>
summary {
  cursor: pointer;
  font-weight: 600;
  color: var(--hd-c-link);
}
.row {
  gap: 10px;
  margin: 10px 0;
}
p {
  margin: 8px 0;
}
</style>
