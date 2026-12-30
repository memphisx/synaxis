<script setup>
import { computed, ref, watch } from 'vue'
const props = defineProps({ plan: Array, clients: Array })
const emit = defineEmits(['swap', 'assign', 'edit'])
const groups = computed(() => {
  const result = []
  props.plan.forEach((step, index) => {
    if (result.at(-1)?.number !== step.Number)
      result.push({ number: step.Number, items: [] })
    result.at(-1).items.push({ ...step, index })
  })
  return result
})
const selected = ref(null)
const target = ref(-1)
const status = ref('')
watch(
  () => props.plan.length,
  () => {
    selected.value = null
    target.value = -1
  },
)
function endDrag() {
  selected.value = null
  target.value = -1
}
function drag(event, item) {
  selected.value = item
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData(
    'application/x-synaxis-plan',
    item.client || 'Task ' + (item.index + 1),
  )
}
function apply(index) {
  const item = selected.value
  selected.value = null
  target.value = -1
  if (!item || !props.plan[index]) return
  if (item.client) {
    if (!props.clients.includes(item.client)) return
    emit('assign', index, item.client)
    status.value = 'Assigned task ' + (index + 1) + ' to ' + item.client
  } else if (item.index !== index && props.plan[item.index]) {
    emit('swap', item.index, index - item.index)
    status.value = 'Swapped tasks ' + (item.index + 1) + ' and ' + (index + 1)
  }
}
function selectClient(client) {
  selected.value = selected.value?.client === client ? null : { client }
}
</script>
<template>
  <section
    class="plan-map"
    aria-label="Workflow map"
    @keydown.esc="selected = null"
    @dragend="endDrag"
  >
    <div class="heading">
      <b>Workflow map</b
      ><small>{{ plan.length }} tasks · {{ groups.length }} stages</small>
    </div>
    <p>
      Drag tasks to swap positions. Select a client and then a task to assign
      it. Open a task to edit its instructions.
    </p>
    <div class="roster" role="group" aria-label="Assign a client">
      <button
        v-for="client in clients"
        :key="client"
        type="button"
        draggable="true"
        :aria-pressed="selected?.client === client"
        @click="selectClient(client)"
        @dragstart="drag($event, { client })"
      >
        {{ client }}
      </button>
    </div>
    <div class="track" tabindex="0" aria-label="Workflow stages">
      <div v-for="group in groups" :key="group.number" class="stage">
        <small
          >Stage {{ group.number }}
          {{ group.items.length > 1 ? '· Parallel' : '' }}</small
        >
        <button
          v-for="item in group.items"
          :key="item.index"
          type="button"
          class="card"
          draggable="true"
          :class="{
            target: target === item.index,
            source: selected?.index === item.index,
          }"
          :aria-label="
            (selected?.client
              ? 'Assign ' + selected.client + ' to task '
              : 'Edit task ') +
            (item.index + 1)
          "
          @dragstart="drag($event, { index: item.index })"
          @dragover.prevent="target = item.index"
          @dragleave="target = -1"
          @drop.prevent="apply(item.index)"
          @click="
            selected?.client ? apply(item.index) : emit('edit', item.index)
          "
        >
          <b>{{ item.index + 1 }} · {{ item.To || 'Select client' }}</b>
          <small v-if="item.Needs?.length"
            >After tasks {{ item.Needs.join(', ') }}</small
          >
          <span>{{ item.Description || 'Add instructions' }}</span>
        </button>
      </div>
    </div>
    <span class="sr-only" role="status">{{ status }}</span>
  </section>
</template>
<style scoped>
.plan-map {
  min-width: 0;
  max-width: 100%;
  padding: 16px;
  background: var(--hd-c-pressed);
  border-radius: 14px;
}
.heading,
.roster {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.heading {
  justify-content: space-between;
}
p {
  margin: 6px 0 12px;
  font-size: 13px;
}
button {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  font: inherit;
  color: inherit;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.roster button {
  border-radius: 18px;
  padding: 5px 12px;
  max-width: 100%;
}
button[aria-pressed='true'],
button:focus-visible,
button.target,
button:hover {
  outline: 2px solid var(--hd-c-link);
  outline-offset: 1px;
}
.track {
  display: flex;
  gap: 32px;
  overflow-x: auto;
  padding: 14px 4px 8px;
  scroll-snap-type: x proximity;
}
.stage {
  position: relative;
  min-width: 0;
  flex: 1 0 min(198px, 90%);
  display: flex;
  flex-direction: column;
  gap: 9px;
  scroll-snap-align: center;
}
.stage + .stage:before {
  content: '→';
  position: absolute;
  left: -26px;
  top: 52px;
  color: var(--hd-c-link);
  font-size: 20px;
}
.card {
  display: grid;
  text-align: left;
  gap: 5px;
  border-radius: 10px;
  padding: 12px;
  cursor: grab;
  font-size: 13px;
  border-inline-start: 3px solid var(--hd-c-link);
}
.card b {
  color: var(--hd-c-link);
}
.card span {
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.source {
  opacity: 0.6;
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
