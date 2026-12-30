<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { promptBytes } from './promptFile.js'

const props = defineProps({ disabled: Boolean })
const draft = defineModel({ type: String, default: '' })
const Recognition =
  window.isSecureContext &&
  (window.SpeechRecognition || window.webkitSpeechRecognition)
const expanded = ref(false)
const phase = ref('')
const preview = ref('')
const reviewing = ref(false)
const error = ref('')
const combined = computed(
  () =>
    draft.value +
    (draft.value && !/\s$/.test(draft.value) ? ' ' : '') +
    preview.value,
)
const oversized = computed(() => promptBytes(combined.value) > 4096)
let current, timeout

function cancel() {
  clearTimeout(timeout)
  const previous = current
  current = null
  phase.value = preview.value = error.value = ''
  expanded.value = false
  reviewing.value = false
  try {
    previous?.abort()
  } catch {
    // A recognizer can already have stopped when the browser reports an error.
  }
}
function fail(message) {
  cancel()
  expanded.value = true
  error.value = message
}
function finish() {
  if (!current || phase.value === 'Finishing…') return
  phase.value = 'Finishing…'
  clearTimeout(timeout)
  timeout = setTimeout(
    () => fail('No response. Try again or type your message.'),
    8000,
  )
  try {
    current.stop()
  } catch {
    fail('Unable to finish dictation.')
  }
}
function start() {
  if (current || props.disabled || document.hidden) return
  error.value = preview.value = ''
  try {
    const recognizer = (current = new Recognition())
    recognizer.lang = navigator.language
    recognizer.continuous = false
    recognizer.interimResults = false
    recognizer.onstart = () => {
      if (current === recognizer && phase.value === 'Starting…')
        phase.value = 'Listening…'
    }
    recognizer.onresult = (event) => {
      if (current !== recognizer) return
      preview.value = Array.from(event.results)
        .filter((r) => r.isFinal)
        .map((r) => r[0].transcript)
        .join(' ')
        .replace(/[\x00-\x1f\x7f-\x9f]+/g, ' ')
        .trim()
    }
    recognizer.onerror = (event) => {
      if (current !== recognizer) return
      fail(
        {
          'not-allowed': 'Microphone access denied. Check browser permissions.',
          'no-speech': 'No speech detected. Try again.',
          'audio-capture': 'No microphone available.',
          network: 'Speech recognition service unavailable.',
        }[event.error] ||
          'Dictation unavailable. Try your keyboard microphone.',
      )
    }
    recognizer.onend = () => {
      if (current !== recognizer) return
      current = null
      clearTimeout(timeout)
      phase.value = ''
      reviewing.value = !!preview.value
      if (!preview.value) error.value = 'No speech detected. Try again.'
    }
    phase.value = 'Starting…'
    timeout = setTimeout(finish, 60000)
    recognizer.start()
  } catch {
    fail('Cannot start dictation. Check microphone access.')
  }
}
function insert() {
  if (props.disabled || current || !preview.value || oversized.value) return
  draft.value = combined.value
  cancel()
}
function hide() {
  if (document.hidden && current) cancel()
}
watch(
  () => props.disabled,
  (value) => {
    if (value) cancel()
  },
)
onMounted(() => document.addEventListener('visibilitychange', hide))
onUnmounted(() => {
  document.removeEventListener('visibilitychange', hide)
  cancel()
})
</script>
<template>
  <div v-if="Recognition" class="dictation">
    <q-btn
      v-if="!expanded"
      flat
      dense
      no-caps
      color="primary"
      label="Dictate"
      :disable="disabled"
      @click="expanded = true"
    />
    <div v-else class="review">
      <p>
        Your browser may send audio to its speech service. Avoid sensitive
        information. Review the text before adding it to your draft.
      </p>
      <p v-if="phase || error" role="status">{{ error || phase }}</p>
      <template v-if="reviewing">
        <q-input autogrow outlined v-model="preview" label="Review dictation" />
        <p v-if="oversized" role="alert">
          Shorten the text to fit the 4096-byte draft limit.
        </p>
      </template>
      <div class="row q-gutter-sm">
        <q-btn
          v-if="phase"
          no-caps
          outline
          label="Finish dictation"
          :disable="phase === 'Finishing…'"
          @click="finish"
        />
        <q-btn
          v-else-if="reviewing"
          no-caps
          color="primary"
          label="Add to draft"
          :disable="disabled || oversized || !preview.trim()"
          @click="insert"
        />
        <q-btn
          v-else
          no-caps
          outline
          label="Start microphone"
          :disable="disabled"
          @click="start"
        />
        <q-btn flat no-caps label="Cancel dictation" @click="cancel" />
      </div>
    </div>
  </div>
</template>
<style scoped>
.review {
  background: var(--hd-c-surface);
  border: 1px solid var(--hd-c-divider);
  padding: 14px;
  border-radius: 12px;
  margin-block: 10px;
  overflow-wrap: anywhere;
}
.review p {
  margin: 0 0 10px;
}
.review .row {
  padding-top: 10px;
}
</style>
