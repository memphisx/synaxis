<script setup>
import { ref, onBeforeUnmount } from 'vue'
defineProps({ disabled: Boolean })
const image = defineModel({ type: String, default: '' })
const emit = defineEmits(['reading'])
const input = ref()
const error = ref('')
let active = true
onBeforeUnmount(() => {
  active = false
})
async function select(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file) return
  error.value = ''
  if (
    !['image/jpeg', 'image/png'].includes(file.type) ||
    file.size > 12 * 1024 ** 2
  ) {
    error.value = 'Choose a JPEG or PNG up to 12 MiB.'
    return
  }
  emit('reading', true)
  const url = URL.createObjectURL(file)
  try {
    const source = new Image()
    source.src = url
    await source.decode()
    if (!active) return
    const canvas = document.createElement('canvas')
    const scale = Math.min(1, 1600 / Math.max(source.width, source.height))
    canvas.width = Math.max(1, Math.round(source.width * scale))
    canvas.height = Math.max(1, Math.round(source.height * scale))
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#fff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(source, 0, 0, canvas.width, canvas.height)
    for (const quality of [0.9, 0.75, 0.55, 0.35]) {
      const result = canvas.toDataURL('image/jpeg', quality)
      if (
        result.startsWith('data:image/jpeg;base64,') &&
        result.split(',')[1].length <= 512 * 1024
      ) {
        image.value = result
        return
      }
    }
    error.value = 'Choose a smaller image.'
  } catch {
    error.value = 'Could not read this image. Choose another JPEG or PNG.'
  } finally {
    URL.revokeObjectURL(url)
    if (active) emit('reading', false)
  }
}
</script>
<template>
  <div>
    <input
      hidden
      ref="input"
      type="file"
      accept="image/png,image/jpeg"
      aria-label="Choose an image"
      @change="select"
    />
    <q-btn
      v-if="!image"
      flat
      dense
      no-caps
      color="primary"
      label="Attach image"
      :disable="disabled"
      @click="input.click()"
    />
    <div v-else class="row items-center q-gutter-sm">
      <img
        :src="image"
        width="76"
        height="60"
        style="object-fit: contain"
        alt="Prepared image attachment"
      />
      <small>Compressed preview · Sent with your prompt</small>
      <q-btn
        flat
        dense
        no-caps
        color="primary"
        label="Remove image"
        :disable="disabled"
        @click="image = ''"
      />
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </div>
</template>
