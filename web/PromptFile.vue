<script setup>
import { computed, ref } from 'vue'
import { appendFile, promptBytes, readPromptFile } from './promptFile.js'

defineProps({ disabled: Boolean })
const draft = defineModel({ type: String, default: '' })
const picker = ref()
const preview = ref('')
const error = ref('')
const reading = ref(false)
const combined = computed(() => appendFile(draft.value, preview.value))
const size = computed(() => promptBytes(combined.value))
async function select(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file) return
  reading.value = true
  error.value = ''
  preview.value = ''
  try {
    preview.value = await readPromptFile(file)
  } catch (e) {
    error.value = e.message
  } finally {
    reading.value = false
  }
}
function insert() {
  if (!preview.value || size.value > 4096) return
  draft.value = combined.value
  preview.value = ''
}
</script>
<template>
  <div class="prompt-file">
    <input
      ref="picker"
      type="file"
      hidden
      aria-label="Choose a text file"
      @change="select"
    />
    <div class="row items-center justify-between">
      <q-btn
        flat
        dense
        no-caps
        color="primary"
        label="Attach text file"
        :disable="reading || disabled"
        @click="picker.click()"
      />
      <small :class="{ 'text-negative': size > 4096 }"
        >{{ size }} / 4096 bytes{{ preview ? ' with file' : '' }}</small
      >
    </div>
    <p v-if="error" role="alert" class="text-negative">{{ error }}</p>
    <div v-if="preview" class="preview">
      <strong>Review file contents</strong>
      <pre>{{ preview }}</pre>
      <p v-if="size > 4096" role="alert" class="text-negative">
        Shorten your draft or choose a smaller file.
      </p>
      <p v-else>
        The filename and text will be added to your editable prompt. Remove
        secrets before sending to the provider.
      </p>
      <div class="row justify-end q-gutter-sm">
        <q-btn flat no-caps label="Discard file" @click="preview = ''" />
        <q-btn
          color="primary"
          no-caps
          label="Insert into prompt"
          :disable="disabled || size > 4096"
          @click="insert"
        />
      </div>
    </div>
  </div>
</template>
<style scoped>
.prompt-file {
  margin: 4px 0 8px;
}
.preview {
  padding: 12px;
  border: 1px solid var(--hd-c-divider);
  border-radius: 12px;
}
pre {
  max-height: 26vh;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
