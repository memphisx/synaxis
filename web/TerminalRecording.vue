<script setup>
import { ref, watch } from 'vue'
import { exportFile } from 'quasar'
import { recording } from './recording.js'
const props = defineProps({ running: Boolean, columns: Number })
const state = ref(''),
  reason = ref(''),
  confirm = ref(false)
let cast
function start() {
  cast = recording(props.columns || 100, 30)
  state.value = 'Recording'
  confirm.value = false
  reason.value = ''
}
function stop(why) {
  if (state.value !== 'Recording') return
  state.value = 'Stopped'
  reason.value = cast.empty ? 'No new output' : why
}
function save() {
  if (
    exportFile('terminal.cast', cast.export(), 'application/x-asciicast') ===
    true
  )
    clear()
  else reason.value = 'Download failed'
}
function clear() {
  cast = null
  state.value = ''
  reason.value = ''
}
watch(
  () => props.running,
  (v) => {
    if (!v) {
      confirm.value = false
      stop('Session ended')
    }
  },
)
defineExpose({
  write(bytes, cols, rows) {
    if (state.value === 'Recording' && !cast.write(bytes, cols, rows))
      stop('Limit reached')
  },
  gap() {
    stop('Output interrupted')
  },
})
</script>
<template>
  <div class="recorder" v-if="running || state">
    <template v-if="!state">
      <q-btn flat dense no-caps label="Record output" @click="confirm = true" />
      <q-dialog v-model="confirm">
        <q-card class="q-pa-md" style="max-width: 390px">
          <strong>Record new terminal output?</strong>
          <p>
            Echoed input and secrets on screen can appear in the file. Recording
            stays in this tab until you save it, up to 4 MiB. Switching
            sessions, changing views or leaving this page discards it.
          </p>
          <div class="row justify-end">
            <q-btn flat no-caps @click="confirm = false" label="Cancel" />
            <q-btn
              flat
              no-caps
              color="primary"
              label="Start recording"
              :disable="!running"
              @click="start"
            />
          </div>
        </q-card>
      </q-dialog>
    </template>
    <q-btn
      v-else-if="state === 'Recording'"
      dense
      flat
      no-caps
      label="● Stop recording"
      @click="stop('')"
    />
    <template v-else>
      <span role="status">{{ reason }}</span>
      <q-btn
        v-if="!cast.empty"
        dense
        flat
        no-caps
        label="Save recording"
        @click="save"
      />
      <q-btn dense flat no-caps label="Discard" @click="clear" />
    </template>
  </div>
</template>
<style scoped>
.recorder {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
  white-space: normal;
  justify-content: flex-end;
}
.recorder :deep(.q-btn) {
  font: inherit;
  min-height: 22px;
  padding: 0 4px;
}
</style>
