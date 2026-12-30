<script setup>
import { ref, computed } from 'vue'
import { readTextArtifact } from './promptFile.js'
import { Notify, exportFile } from 'quasar'
const props = defineProps({
  project: Object,
  flows: Array,
  save: Function,
  connected: Boolean,
})
const draft = ref(null)
const busy = ref(false)
const picker = ref()
const results = computed(() =>
  props.flows.flatMap((flow) =>
    flow.tasks
      .filter((t) => t.Status === 'completed' && t.Result)
      .map((t) => ({
        label: flow.Name + ' · Stage ' + t.Workflow.Number + ' · ' + t.To,
        task: t,
      })),
  ),
)
function useResult(item) {
  if (!item) return
  if (size(item.task.Result) > 4096)
    return Notify.create('This result exceeds the 4096-byte note limit.')
  draft.value.ID = item.task.ID
  draft.value.Result = item.task.Result
}
async function read(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file || busy.value || draft.value.Result) return
  busy.value = true
  try {
    const { name, text } = await readTextArtifact(file)
    if (!draft.value.Description && size(name) <= 80)
      draft.value.Description = name
    draft.value.Result = text
  } catch (e) {
    Notify.create(e.message)
  } finally {
    busy.value = false
  }
}
function download(note) {
  const title = note.Title.replace(/[^a-zA-Z0-9_-]/g, '_')
  if (
    exportFile(
      title + '-v' + note.Version + '.txt',
      note.Text,
      'text/plain;charset=utf-8',
    ) !== true
  )
    Notify.create('Download unavailable.')
}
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
      <p>
        Review imported text before saving. Files must be plain UTF-8 up to 4096
        bytes. Clear the note text to import a replacement.
      </p>
      <input
        type="file"
        hidden
        ref="picker"
        aria-label="Choose project text file"
        @change="read"
      />
      <q-btn
        flat
        no-caps
        label="Import text file"
        :disable="busy || !!draft.Result"
        @click="picker.click()"
      />
      <q-select
        v-if="results.length"
        :options="results"
        :model-value="null"
        label="Import published result"
        @update:model-value="useResult"
        :disable="busy || !!draft.Result"
        dense
        outlined
      />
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
        @update:model-value="draft.ID = undefined"
        maxlength="4096"
        :hint="size(draft.Result) + ' / 4096 bytes'"
        :disable="busy"
      />
      <p v-if="draft.ID">
        This revision will link to the published result. Editing the text
        removes the link.
      </p>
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
        <div v-if="note.Source">
          From {{ note.Source.Workflow }} · Stage {{ note.Source.Stage }} ·
          {{ note.Source.Client }}
          <div v-if="note.Source.Commit">
            Source commit · {{ note.Source.Commit.Branch || 'Detached HEAD' }} ·
            <code>{{ note.Source.Commit.Head }}</code>
          </div>
        </div>
        <p>{{ note.Text }}</p>
        <q-btn
          dense
          flat
          no-caps
          label="Download revision"
          @click="download(note)"
        />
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
          · {{ new Date(d.At).toLocaleString()
          }}<span v-if="d.By"> · by {{ d.By }}</span>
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
