<script setup>
import { computed, ref, watch, onUnmounted } from 'vue'
import { exportFile, Notify } from 'quasar'
import { snapshots, saveSnapshot, readSnapshot } from './transcripts.js'
const props = defineProps({
  source: Function,
  insert: Boolean,
  disabled: Boolean,
})
const emit = defineEmits(['restore'])
function restore() {
  if (!matches.value.trim() || props.disabled) return
  emit('restore', matches.value)
  open.value = false
}
const supported = Boolean(
  globalThis.crypto?.subtle && globalThis.crypto.randomUUID,
)
const open = ref(false),
  busy = ref(false),
  rows = ref([]),
  selected = ref(''),
  text = ref(''),
  password = ref(''),
  query = ref(''),
  days = ref(7),
  error = ref(''),
  confirm = ref(false)
const viewing = computed(() => !props.source && !!text.value)
const matches = computed(() =>
  query.value
    ? text.value
        .split('\n')
        .filter((line) =>
          line.toLowerCase().includes(query.value.toLowerCase()),
        )
        .join('\n')
    : text.value,
)
const size = computed(() => new TextEncoder().encode(text.value).length)
let timer
function clear() {
  text.value = password.value = query.value = error.value = ''
  confirm.value = false
}
function refresh() {
  try {
    rows.value = snapshots(localStorage)
    if (!rows.value.some((row) => row.id === selected.value)) {
      clear()
      selected.value = rows.value[0]?.id || ''
    }
  } catch {
    error.value = 'Browser storage unavailable.'
  }
}
function show() {
  clear()
  open.value = true
  if (props.source) text.value = props.source()
  else {
    refresh()
    timer = setInterval(refresh, 30000)
  }
}
watch(open, (v) => {
  if (!v) {
    clearInterval(timer)
    clear()
  }
})
onUnmounted(() => clearInterval(timer))
async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (props.source) {
      await saveSnapshot(localStorage, text.value, password.value, days.value)
      open.value = false
      Notify.create('Encrypted snapshot saved in History on this device.')
    } else {
      const id = selected.value
      const result = await readSnapshot(localStorage, id, password.value)
      if (open.value && selected.value === id) text.value = result
    }
  } catch {
    error.value = props.source
      ? 'Unable to save. Check browser storage and available space.'
      : 'Cannot unlock. Check the passphrase or snapshot availability.'
  } finally {
    busy.value = false
    password.value = ''
  }
}
function remove() {
  try {
    localStorage.removeItem(selected.value)
    clear()
    refresh()
  } catch {
    error.value = 'Cannot delete this snapshot.'
  }
}
function download() {
  if (
    exportFile(
      'synaxis-snapshot.txt',
      matches.value,
      'text/plain;charset=utf-8',
    ) !== true
  )
    Notify.create('Download unavailable.')
}
</script>
<template>
  <q-btn
    flat
    dense
    no-caps
    color="primary"
    :disable="disabled"
    :label="
      source
        ? 'Save snapshot'
        : insert
          ? 'Recover from snapshot'
          : 'Local snapshots'
    "
    @click="show"
  />
  <q-dialog v-if="open" v-model="open" :persistent="busy">
    <q-card style="width: 640px; max-width: 94vw">
      <q-card-section class="column q-gutter-sm">
        <h2>{{ source ? 'Save an encrypted copy' : 'Local snapshots' }}</h2>
        <p v-if="!supported">
          Snapshot encryption requires HTTPS or localhost.
        </p>
        <template v-else>
          <p>
            Stored in this browser only. Anyone using this browser can see
            expiry dates and delete copies. Lost passphrases cannot be
            recovered.
          </p>
          <template v-if="source">
            <q-input
              outlined
              rows="6"
              v-model="text"
              type="textarea"
              label="Review and remove sensitive text"
              :hint="Math.ceil(size / 1024) + ' / 256 KiB'"
              :error="size > 262144"
            />
            <q-select
              outlined
              dense
              label="Keep for"
              emit-value
              map-options
              :options="
                [1, 7, 30].map((value) => ({
                  label: value + ' day' + (value === 1 ? '' : 's'),
                  value,
                }))
              "
              v-model="days"
            />
          </template>
          <template v-else-if="rows.length">
            <q-select
              outlined
              dense
              label="Snapshot"
              :disable="busy"
              :options="
                rows.map((r) => ({
                  label:
                    r.id.slice(-6) +
                    ' · expires ' +
                    new Date(r.expires).toLocaleString(),
                  value: r.id,
                }))
              "
              v-model="selected"
              emit-value
              map-options
              @update:model-value="clear"
            />
            <template v-if="viewing">
              <q-input
                outlined
                dense
                type="search"
                label="Find lines"
                v-model="query"
              />
              <pre>{{ matches || 'No matching lines.' }}</pre>
              <q-btn
                no-caps
                flat
                label="Export visible text unencrypted"
                :disable="!matches"
                @click="download"
              />
              <template v-if="insert">
                <p>
                  Only the lines shown above will be added to the draft. Review
                  them and check the destination before starting.
                </p>
                <q-btn
                  no-caps
                  color="primary"
                  label="Add visible text to draft"
                  :disable="disabled || !matches.trim()"
                  @click="restore"
                />
              </template>
              <q-btn no-caps flat label="Lock snapshot" @click="clear" />
            </template>
          </template>
          <p v-else>No saved snapshots in this browser.</p>
          <template v-if="source || (selected && !viewing)">
            <q-input
              outlined
              dense
              type="password"
              autocomplete="off"
              label="Snapshot passphrase"
              :hint="
                source ? 'At least 12 characters. Use a unique passphrase.' : ''
              "
              v-model="password"
              :disable="busy"
            />
            <q-btn
              color="primary"
              no-caps
              :label="source ? 'Encrypt and save' : 'Unlock snapshot'"
              :loading="busy"
              :disable="
                !password ||
                (source &&
                  (!text.trim() || size > 262144 || password.length < 12))
              "
              @click="submit"
            />
          </template>
          <q-btn
            v-if="!source && selected"
            flat
            color="negative"
            no-caps
            :disable="busy"
            :label="confirm ? 'Confirm permanent deletion' : 'Delete snapshot'"
            @click="confirm ? remove() : (confirm = true)"
          />
          <p role="alert" v-if="error">{{ error }}</p>
        </template>
        <q-btn
          flat
          no-caps
          label="Close snapshots"
          :disable="busy"
          @click="open = false"
        />
      </q-card-section>
    </q-card>
  </q-dialog>
</template>
<style scoped>
pre {
  max-height: 35vh;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
h2 {
  font-size: 1.25rem;
  line-height: 1.4;
}
</style>
