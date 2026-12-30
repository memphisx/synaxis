<script setup>
import { ref, computed } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  project: Object,
  flows: Array,
  save: Function,
  connected: Boolean,
})
const draft = ref(null)
const busy = ref(false)
const notes = computed(() => props.project.Notes || [])
const titles = computed(() => new Set(notes.value.map((n) => n.Title)))
function edit(note) {
  draft.value = {
    Description: note?.Title || '',
    Result: note?.Text || '',
    Version: note ? notes.value.find((n) => n.Title === note.Title).Version : 0,
  }
}
const size = (value) => new TextEncoder().encode(value).length
const valid = computed(() => {
  const { Description, Result, Version } = draft.value
  return (
    Description.trim() &&
    size(Description) <= 80 &&
    Result.trim() &&
    size(Result) <= 4096 &&
    (Version ||
      ![...titles.value].some(
        (t) => t.toLowerCase() === Description.trim().toLowerCase(),
      ))
  )
})
async function submit() {
  if (!valid.value || busy.value) return
  busy.value = true
  try {
    await props.save({
      Action: 'note',
      ProjectID: props.project.ID,
      ...draft.value,
    })
    draft.value = null
  } catch {
    Notify.create(
      'Could not save. Check the latest note version before trying again.',
    )
  } finally {
    busy.value = false
  }
}
const decisions = computed(() =>
  props.flows
    .flatMap((flow) =>
      flow.tasks.flatMap((t) =>
        (t.Decisions || []).map((d) => ({
          ...d,
          flow: flow.Name,
          stage: t.Workflow.Number,
          client: t.To,
        })),
      ),
    )
    .sort((a, b) => Date.parse(b.At) - Date.parse(a.At)),
)
</script>
<template>
  <details class="notes">
    <summary>Project notes · {{ titles.size }} / 8</summary>
    <p>
      Operators can include a specific revision in workflow instructions. Keep
      credentials out of notes. The five latest versions of each title are
      retained.
    </p>
    <q-btn
      flat
      no-caps
      v-if="!project.Archived && !draft && titles.size < 8"
      label="Add project note"
      @click="edit()"
      :disable="!connected"
    />
    <div v-if="draft" class="column q-gutter-md q-my-md">
      <q-input
        v-model="draft.Description"
        outlined
        dense
        label="Note title"
        maxlength="80"
        :disable="busy || !!draft.Version"
      />
      <q-input
        v-model="draft.Result"
        outlined
        dense
        autogrow
        label="Note text"
        maxlength="4096"
        :hint="size(draft.Result) + ' / 4096 bytes'"
        :disable="busy"
      />
      <div>
        <q-btn
          color="primary"
          no-caps
          :label="draft.Version ? 'Save revision' : 'Save note'"
          :loading="busy"
          :disable="!connected || !valid || project.Archived"
          @click="submit"
        />
        <q-btn
          flat
          no-caps
          label="Cancel"
          :disable="busy"
          @click="draft = null"
        />
      </div>
    </div>
    <details v-for="title in titles" :key="title">
      <summary>{{ title }}</summary>
      <div
        v-for="(note, index) in notes.filter((n) => n.Title === title)"
        :key="note.Version"
        class="version"
      >
        <b>Revision {{ note.Version }}</b> ·
        {{ new Date(note.At).toLocaleString() }}
        <p>{{ note.Text }}</p>
        <q-btn
          v-if="!project.Archived && !draft"
          dense
          flat
          no-caps
          :label="index ? 'Use as new revision' : 'Revise note'"
          :disable="!connected"
          @click="edit(note)"
        />
      </div>
    </details>
  </details>
  <details v-if="decisions.length" class="notes">
    <summary>Workflow decisions · {{ decisions.length }}</summary>
    <ol>
      <li v-for="(d, i) in decisions" :key="i">
        <b>{{ d.flow }} · Stage {{ d.stage }} · {{ d.client }}</b>
        <div>
          {{
            {
              approve: 'Approved',
              reject: 'Rejected',
              publish: 'Result published',
            }[d.Action] || d.Action
          }}
          · {{ new Date(d.At).toLocaleString() }}
        </div>
      </li>
    </ol>
  </details>
</template>
<style scoped>
.notes {
  margin: 12px 0;
  overflow-wrap: anywhere;
}
summary {
  color: var(--hd-c-link);
  cursor: pointer;
  font-weight: 600;
  padding: 6px 0;
}
.version,
li {
  margin: 8px 0;
  padding: 10px 12px;
  border-inline-start: 3px solid var(--hd-c-divider);
}
.version p {
  white-space: pre-wrap;
  margin: 8px 0;
}
</style>
