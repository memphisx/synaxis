<script setup>
import { ref, watch, onUnmounted, shallowRef } from 'vue'
const props = defineProps({ data: String, mime: String, name: String })
const canvas = ref(),
  doc = shallowRef(),
  page = ref(1),
  error = ref(''),
  busy = ref(false)
let task,
  render,
  generation = 0
function stop() {
  generation++
  render?.cancel()
  task?.destroy()
  doc.value = null
}
onUnmounted(stop)
async function draw(n) {
  const ticket = generation
  busy.value = true
  try {
    const p = await doc.value.getPage(n)
    if (ticket !== generation) return
    const v = p.getViewport({ scale: 1 })
    const viewport = p.getViewport({
      scale: Math.min(2, 1400 / v.width, 1800 / v.height),
    })
    const el = canvas.value
    el.width = viewport.width
    el.height = viewport.height
    render = p.render({
      canvas: el,
      canvasContext: el.getContext('2d'),
      viewport,
    })
    await render.promise
    if (ticket === generation) page.value = n
  } catch {
    if (ticket === generation) error.value = 'Page unavailable.'
  } finally {
    if (ticket === generation) busy.value = false
  }
}
watch(
  () => props.data,
  async (data) => {
    stop()
    error.value = ''
    if (props.mime !== 'application/pdf') return
    const ticket = generation
    busy.value = true
    try {
      const [pdf, url] = await Promise.all([
        import('pdfjs-dist'),
        import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
      ])
      if (ticket !== generation) return
      pdf.GlobalWorkerOptions.workerSrc = url.default
      task = pdf.getDocument({
        data: Uint8Array.from(atob(data), (c) => c.charCodeAt(0)),
        isEvalSupported: false,
        enableXfa: false,
        maxImageSize: 12000000,
      })
      const loaded = await task.promise
      if (ticket !== generation) return
      doc.value = loaded
      await draw(1)
    } catch {
      if (ticket === generation) {
        busy.value = false
        error.value = 'Cannot render this PDF.'
      }
    }
  },
  { immediate: true },
)
</script>
<template>
  <img
    v-if="mime.startsWith('image/')"
    :src="'data:' + mime + ';base64,' + data"
    :alt="name"
    style="max-width: 100%; max-height: 65dvh"
  />
  <template v-else>
    <div class="row items-center q-gutter-sm">
      <q-btn
        v-if="doc"
        dense
        flat
        no-caps
        label="Previous"
        :disable="busy || page <= 1"
        @click="draw(page - 1)"
      />
      <small role="status">{{
        error || (busy ? 'Rendering…' : page + ' / ' + doc?.numPages)
      }}</small>
      <q-btn
        v-if="doc"
        dense
        flat
        no-caps
        label="Next"
        :disable="busy || page >= doc.numPages"
        @click="draw(page + 1)"
      />
    </div>
    <canvas ref="canvas" :aria-label="name" style="max-width: 100%" />
  </template>
</template>
