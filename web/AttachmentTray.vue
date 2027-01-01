<script setup>
import { ref, onBeforeUnmount } from 'vue'
import { checkBatch, prepareFile } from './attachments.js'
const props = defineProps({
  disabled: Boolean,
  images: Boolean,
  tool: String,
  projects: Array,
  projectFiles: Function,
})
const batch = defineModel({ default: () => [] })
const emit = defineEmits(['reading'])
const camera = ref(),
  folder = ref(),
  picker = ref(),
  busy = ref(false),
  error = ref(''),
  project = ref(),
  files = ref([]),
  library = ref(false)
let active = true
onBeforeUnmount(() => (active = false))
function pick(e) {
  add(e.target.files)
  e.target.value = ''
}
function openLibrary() {
  project.value = null
  library.value = true
}
async function add(list) {
  if (!list?.length || props.disabled || busy.value) return
  const selected = Array.from(list)
  busy.value = true
  emit('reading', true)
  error.value = ''
  try {
    if (selected.length + batch.value.length > 8)
      throw Error('Choose up to 8 files.')
    let next = [...batch.value]
    for (let file of selected) {
      if (file.webkitRelativePath) {
        const parts = file.webkitRelativePath.split('/')
        if (
          parts.some((p) => p.startsWith('.')) ||
          /\.(pem|key|jks|pfx|p12|keystore)$/i.test(file.name)
        )
          throw Error('Remove hidden or private files from the folder first.')
        file = new File([file], parts.join(' · '), { type: file.type })
      }
      let files = [file]
      if (/\.zip$/i.test(file.name)) {
        if (file.size > 2 * 1024 * 1024)
          throw Error('Choose a ZIP under 2 MiB.')
        const { unpack } = await import('./unpack.js')
        files = unpack(new Uint8Array(await file.arrayBuffer()))
      }
      for (const child of files)
        next = checkBatch([...next, await prepareFile(child, props.tool)])
    }
    if (!props.images && next.some((f) => f.Kind !== 'text'))
      throw Error('This conversation accepts text and source files only.')
    if (active) batch.value = next
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
    if (active) emit('reading', false)
  }
}
async function browse(p, file) {
  error.value = ''
  try {
    const data = await props.projectFiles(p.ID, file)
    if (!active) return
    if (file) {
      library.value = false
      await add([data])
    } else {
      project.value = p
      files.value = data || []
    }
  } catch {
    error.value = 'Project files unavailable.'
  }
}
defineExpose({ add })
</script>
<template>
  <div class="tray">
    <input
      ref="picker"
      hidden
      type="file"
      accept="*/*"
      multiple
      :aria-label="images ? 'Choose an image' : 'Choose documents'"
      @change="pick"
    />
    <q-btn
      flat
      dense
      no-caps
      color="primary"
      :label="images ? '+ Attach files' : '+ Documents'"
      :disable="disabled || busy"
      @click="picker.click()"
    />
    <input
      ref="folder"
      type="file"
      hidden
      multiple
      webkitdirectory
      @change="pick"
      aria-label="Choose a folder"
    />
    <input
      type="file"
      ref="camera"
      hidden
      accept="image/jpeg"
      capture="environment"
      aria-label="Capture photo"
      @change="pick"
    />
    <q-btn
      flat
      dense
      color="primary"
      no-caps
      label="Camera"
      :disable="disabled || busy"
      v-if="images && $q.platform.is.mobile"
      @click="camera.click()"
    />
    <q-btn
      v-if="$q.platform.is.desktop"
      flat
      dense
      no-caps
      color="primary"
      label="Folder"
      :disable="disabled || busy"
      @click="folder.click()"
    />
    <q-btn
      v-if="projects?.length"
      flat
      dense
      no-caps
      color="primary"
      label="From project"
      :disable="disabled || busy"
      @click="openLibrary"
    />
    <q-dialog v-model="library"
      ><q-card style="width: 440px; max-width: 95vw"
        ><q-card-section>
          <div class="text-subtitle1">
            {{ project?.Name || 'Project files' }}
          </div>
          <q-list v-if="!project"
            ><q-item
              clickable
              v-for="p in projects"
              :key="p.ID"
              @click="browse(p)"
              >{{ p.Name }}</q-item
            ></q-list
          >
          <template v-else
            ><q-btn flat label="Back" @click="project = null" />
            <div v-if="!files.length">No files in this project.</div>
            <q-list
              ><q-item
                clickable
                v-for="f in files"
                :key="f.ID"
                @click="browse(project, f)"
                >{{ f.Name }}</q-item
              ></q-list
            ></template
          >
          <q-btn flat v-close-popup label="Close" /></q-card-section></q-card
    ></q-dialog>
    <div v-for="(file, i) in batch" :key="i" class="tile">
      <img
        v-if="file.Kind === 'image'"
        :src="file.Data"
        alt="Prepared image attachment"
      />
      <div>
        <b>{{ file.Name }}</b><small
          >{{
            file.Kind === 'text'
              ? 'Text'
              : file.Kind === 'pdf'
                ? 'PDF'
                : 'Compressed image'
          }}
          · {{ Math.ceil((file.Data.length * 0.75) / 1024) }} KiB</small
        >
      </div>
      <button
        type="button"
        :disabled="disabled || busy"
        :aria-label="'Remove ' + file.Name"
        @click="batch = batch.filter((_, j) => i !== j)"
      >
        ×
      </button>
    </div>
    <small v-if="busy">Preparing…</small
    ><small v-if="error" role="alert">{{ error }}</small>
  </div>
</template>
<style scoped>
.tray,
.tile {
  display: flex;
  gap: 6px;
  align-items: center;
  min-width: 0;
  flex-wrap: wrap;
}
.tile {
  background: var(--hd-c-pressed);
  border-radius: 10px;
  padding: 4px 8px;
  font-size: 12px;
  flex-wrap: nowrap;
}
img {
  width: 38px;
  height: 38px;
  object-fit: cover;
  border-radius: 7px;
}
b,
small {
  display: block;
  max-width: 160px;
  text-overflow: ellipsis;
  white-space: nowrap;
  overflow: hidden;
}
button {
  background: none;
  border: 0;
  color: inherit;
  font-size: 20px;
  cursor: pointer;
}
[role='alert'] {
  white-space: normal;
  max-width: 100%;
  color: var(--q-negative);
}
</style>
