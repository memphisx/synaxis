<script setup>
import { computed, ref } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({ row: Object, api: Function, connected: Boolean })
const emit = defineEmits(['saved'])
const editing = ref(false),
  busy = ref(false),
  title = ref(''),
  group = ref(''),
  tags = ref(''),
  pinned = ref(false),
  archived = ref(false),
  revision = ref(0)
function edit() {
  const l = props.row.Label
  group.value = l?.Group || ''
  title.value = l?.Title || ''
  tags.value = l?.Tags?.join(', ') || ''
  pinned.value = !!l?.Pinned
  archived.value = !!l?.Archived
  revision.value = l?.Revision || 0
  editing.value = true
}
const list = computed(() => [
  ...new Set(
    tags.value
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean),
  ),
])
const validTags = computed(
  () =>
    list.value.length <= 10 &&
    list.value.every((t) => /^[A-Za-z0-9_-]{1,48}$/.test(t)),
)
const validGroup = computed(() => /^[a-zA-Z0-9_-]{0,48}$/.test(group.value))
const validTitle = computed(
  () => new TextEncoder().encode(title.value).length <= 160,
)
async function save() {
  busy.value = true
  try {
    await props.api({
      Action: 'organize',
      Node: props.row.client,
      ID: props.row.ID,
      Label: {
        Title: title.value,
        Group: group.value,
        Tags: list.value,
        Pinned: pinned.value && !archived.value,
        Archived: archived.value,
        Revision: revision.value,
      },
    })
    editing.value = false
    emit('saved')
  } catch {
    Notify.create(
      'Could not save. Check your connection and reopen the editor for the latest version.',
    )
    emit('saved')
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="q-mb-md">
    <q-btn
      v-if="!editing"
      flat
      no-caps
      color="primary"
      label="Organize session"
      :disable="!connected"
      @click="edit"
    />
    <template v-else>
      <q-input
        dense
        outlined
        label="Session title"
        v-model="title"
        :error="!validTitle"
        error-message="Use up to 160 bytes"
        maxlength="160"
      />
      <q-input
        dense
        outlined
        label="Session group"
        v-model="group"
        maxlength="48"
        :error="!validGroup"
        error-message="Letters, digits, underscores and hyphens only."
        hint="Shared across clients. Leave blank to ungroup."
      />
      <q-input
        dense
        outlined
        label="Tags"
        v-model="tags"
        :error="!validTags"
        error-message="Up to 10 tags. Use letters, digits, underscores and hyphens."
        hint="Comma-separated · visible to all operators"
      />
      <q-toggle label="Pin" v-model="pinned" :disable="archived" />
      <q-toggle
        v-if="row.Ended"
        label="Archive"
        v-model="archived"
        @update:model-value="
          (v) => {
            if (v) pinned = false
          }
        "
      />
      <p>
        Archiving hides the record from the default History view. The same
        retention limit applies.
      </p>
      <q-btn
        no-caps
        label="Save details"
        color="primary"
        :loading="busy"
        :disable="!connected || !validTags || !validTitle || !validGroup"
        @click="save"
      />
      <q-btn
        no-caps
        flat
        label="Cancel"
        :disable="busy"
        @click="editing = false"
      />
    </template>
  </div>
</template>
