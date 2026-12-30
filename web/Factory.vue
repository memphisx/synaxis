<script setup>
import { ref, computed } from 'vue'
const props = defineProps({
  clients: Array,
  busy: Boolean,
  connected: Boolean,
  workflows: Array,
  selected: String,
})
const emit = defineEmits(['create', 'select'])
const templates = {
  'Feature delivery': [
    'Plan the change and acceptance criteria.',
    'Implement the approved plan.',
    'Review the implementation.',
    'Run relevant tests and report failures.',
    'Summarize changes, risks and verification.',
  ],
  'Bug investigation': [
    'Reproduce the reported behavior.',
    'Identify the cause and implement a fix.',
    'Verify the fix and regression coverage.',
  ],
  'Independent review': [
    'Review code quality and correctness.',
    'Check test coverage and edge cases.',
    'Summarize findings and recommendations.',
  ],
  Custom: ['', ''],
}
const editing = ref(false),
  name = ref(''),
  preset = ref('Custom'),
  stages = ref([])
function reset(label) {
  preset.value = label
  stages.value = templates[label].map((Description, i) => ({
    To: props.clients[i % props.clients.length] || '',
    Description,
    parallel:
      (label === 'Feature delivery' && i === 3) ||
      (label === 'Independent review' && i === 1),
  }))
}
function edit() {
  reset('Custom')
  name.value = ''
  editing.value = true
}
function saved() {
  editing.value = false
}
defineExpose({ saved, edit })
const plan = computed(() => {
  let number = 0
  return stages.value.map(({ To, Description, parallel }, i) => ({
    To,
    Description,
    Number: !i || !parallel ? ++number : number,
  }))
})
const size = (text) => new TextEncoder().encode(text).length
const valid = computed(
  () =>
    name.value.trim() &&
    size(name.value) <= 100 &&
    stages.value.length >= 2 &&
    plan.value.every(
      (s) =>
        props.clients.includes(s.To) &&
        s.Description.trim() &&
        size(s.Description) <= 4096,
    ),
)
</script>
<template>
  <div>
    <div class="row justify-between items-center">
      <p>Review each handoff before the next client can claim it.</p>
      <q-btn
        v-if="!editing"
        color="primary"
        no-caps
        label="New workflow"
        :disable="!clients.length"
        @click="edit"
      />
    </div>
    <p v-if="!clients.length">Register MCP clients to create workflows.</p>
    <div v-if="editing" class="editor">
      <q-input
        outlined
        dense
        label="Workflow name"
        v-model="name"
        maxlength="100"
      />
      <q-select
        outlined
        dense
        label="Template"
        :options="Object.keys(templates)"
        :model-value="preset"
        @update:model-value="reset"
      />
      <p>
        Include the actual goal and project context in each instruction. Results
        stay visible to you. Add any context you want to share before approving
        the next stage.
      </p>
      <div v-for="(step, i) in stages" :key="i" class="step">
        <b>Stage {{ plan[i].Number }}</b>
        <q-select
          dense
          outlined
          label="Destination client"
          :options="clients"
          v-model="step.To"
        />
        <q-input
          outlined
          dense
          autogrow
          label="Instructions"
          v-model="step.Description"
          maxlength="4096"
          :error="size(step.Description) > 4096"
          hide-bottom-space
          error-message="Use up to 4096 bytes."
        />
        <q-toggle
          v-if="i > 0"
          v-model="step.parallel"
          label="Parallel with previous"
        />
        <q-btn
          flat
          no-caps
          label="Remove"
          :disable="stages.length <= 2"
          @click="stages.splice(i, 1)"
        />
      </div>
      <q-btn
        flat
        no-caps
        label="Add stage"
        :disable="stages.length >= 12"
        @click="
          stages.push({ To: clients[0], Description: '', parallel: false })
        "
      />
      <q-btn
        color="primary"
        no-caps
        label="Create workflow"
        :disable="busy || !connected || !valid"
        @click="
          emit('create', {
            Action: 'workflow',
            Description: name,
            Stages: plan,
          })
        "
      />
      <q-btn
        flat
        no-caps
        label="Cancel"
        :disable="busy"
        @click="editing = false"
      />
    </div>
    <div v-else class="flows">
      <button
        v-for="group in workflows"
        :key="group.ID"
        :aria-pressed="group.ID === selected"
        @click="emit('select', group.ID)"
      >
        <b>{{ group.Name }}</b> ·
        {{ group.tasks.filter((t) => t.Status === 'completed').length }} /
        {{ group.tasks.length }} completed
        <div class="route">
          <span v-for="t in group.tasks" :key="t.ID"
            >{{ t.Workflow.Number }} · {{ t.To }} · {{ t.Status }}</span
          >
        </div>
      </button>
    </div>
  </div>
</template>
<style scoped>
.editor,
.flows {
  display: grid;
  gap: 14px;
  margin-top: 16px;
  grid-template-columns: minmax(0, 1fr);
}
.step,
.flows button {
  border: 1px solid var(--hd-c-divider);
  border-radius: 12px;
  padding: 14px;
}
.step,
.route {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
}
.step .q-field {
  flex: 1 1 190px;
  min-width: 0;
}
.flows button {
  text-align: left;
  background: var(--hd-c-surface);
  font: inherit;
  color: inherit;
  cursor: pointer;
  overflow-wrap: anywhere;
}
.flows button[aria-pressed='true'] {
  border-color: var(--hd-c-link);
}
.route {
  margin-top: 10px;
}
.route span {
  background: var(--hd-c-pressed);
  padding: 6px 10px;
  border-radius: 8px;
  font-size: 13px;
}
</style>
