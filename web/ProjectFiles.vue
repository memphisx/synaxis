<script setup>
import { ref } from 'vue'
import { exportFile } from 'quasar'
import { apiFetch } from './access.js'
const embeddedAndroid = /Android.*; wv\)/.test(navigator.userAgent)
const props = defineProps({
  project: Object,
  token: String,
  connected: Boolean,
})
const files = ref(null),
  pending = ref(null),
  confirm = ref(''),
  busy = ref(false),
  error = ref(''),
  picker = ref()
async function request(method = 'GET', file = null) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const headers = { Authorization: 'Bearer ' + props.token }
    const upload = method === 'POST'
    if (upload)
      headers['X-Synaxis-Filename'] = encodeURIComponent(pending.value.name)
    const res = await apiFetch(
      '/auth/files/' + props.project.ID + (file ? '?id=' + file.ID : ''),
      {
        method,
        headers,
        body: upload ? pending.value : undefined,
        cache: 'no-store',
      },
    )
    if (!res.ok)
      throw new Error(
        {
          400: 'Choose a file with a shorter, plain filename.',
          403: 'Owner access required.',
          404: 'File or project removed. Refresh the list.',
          409: 'Check the project archive status and file limits.',
          413: 'Choose a nonempty file up to 4 MiB.',
        }[res.status] || 'Could not access project files. Try again.',
      )
    if (file && method === 'GET') {
      if (exportFile(file.Name, await res.blob()) !== true)
        throw new Error('Open Synaxis in a browser to download this file.')
    } else {
      files.value = await res.json()
      confirm.value = ''
      if (upload) pending.value = null
    }
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
function choose(e) {
  const f = e.target.files[0]
  e.target.value = ''
  if (!f) return
  error.value =
    f.size > 4194304 || !f.size ? 'Choose a nonempty file up to 4 MiB.' : ''
  pending.value = error.value ? null : f
}
</script>
<template>
  <details class="project-files" @toggle="$event.target.open && request()">
    <summary>Project files{{ files ? ' · ' + files.length : '' }}</summary>
    <div class="line">
      <small>Owners only · Files stay out of agent prompts.</small
      ><q-btn
        dense
        flat
        no-caps
        label="Refresh files"
        :disable="busy"
        @click="request()"
      />
    </div>
    <small v-if="embeddedAndroid && files?.length"
      >Open Synaxis in your browser to download files.</small
    >
    <div v-if="error" role="alert">{{ error }}</div>
    <small v-if="busy" role="status">Working…</small>
    <div v-for="file in files" :key="file.ID" class="line">
      <span>{{ file.Name }} · {{ Math.ceil(file.Size / 1024) }} KiB</span>
      <template v-if="confirm === file.ID">
        <q-btn
          dense
          flat
          no-caps
          label="Cancel"
          :disable="busy"
          @click="confirm = ''"
        />
        <q-btn
          dense
          flat
          no-caps
          color="negative"
          label="Delete permanently"
          :disable="busy || !connected || project.Archived"
          @click="request('DELETE', file)"
        />
      </template>
      <template v-else>
        <q-btn
          dense
          flat
          no-caps
          color="primary"
          v-if="!embeddedAndroid"
          label="Download"
          :disable="busy"
          @click="request('GET', file)"
        />
        <q-btn
          v-if="!project.Archived"
          dense
          flat
          no-caps
          label="Remove file"
          :disable="busy || !connected"
          @click="confirm = file.ID"
        />
      </template>
    </div>
    <div v-if="files && !project.Archived" class="line">
      <input
        hidden
        type="file"
        accept="*/*"
        ref="picker"
        aria-label="Choose project file"
        @change="choose"
      />
      <template v-if="pending">
        <span
          >{{ pending.name }} · {{ Math.ceil(pending.size / 1024) }} KiB</span
        >
        <q-btn
          dense
          flat
          no-caps
          label="Cancel"
          :disable="busy"
          @click="pending = null"
        />
        <q-btn
          dense
          flat
          no-caps
          color="primary"
          label="Upload file"
          :disable="busy || !connected"
          @click="request('POST')"
        />
      </template>
      <template v-else>
        <small
          >{{ files.length ? '' : 'No files yet. ' }}4 MiB per file · 16 files ·
          16 MiB total</small
        >
        <q-btn
          dense
          flat
          no-caps
          color="primary"
          label="Add file"
          :disable="busy || !connected || files.length >= 16"
          @click="picker.click()"
        />
      </template>
    </div>
  </details>
</template>
<style scoped>
.project-files small {
  font-size: 13px;
  font-weight: 400;
  color: var(--muted);
  text-transform: none;
  letter-spacing: normal;
}
summary {
  cursor: pointer;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-block: 4px;
}
.line > :first-child {
  margin-right: auto;
  overflow-wrap: anywhere;
}
</style>
