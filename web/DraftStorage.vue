<script setup>
import { ref, shallowRef, watch, inject } from 'vue'
import { checkBatch } from './attachments.js'
import { draftSlot, unlockDrafts } from './transcripts.js'
const props = defineProps({ state: Object, client: String, job: Object })
const open = ref(false),
  secret = ref(''),
  busy = ref(false),
  error = ref(''),
  erase = ref(false)
const supported = !!globalThis.crypto?.subtle
const vault = shallowRef(null)
const conversations = inject('conversationDrafts')
function reuse(file) {
  try {
    props.state.attachments = checkBatch([...props.state.attachments, file])
    open.value = false
  } catch (e) {
    error.value = e.message
  }
}
const exists = ref(false)
function clear() {
  secret.value = ''
  erase.value = false
}
function show() {
  try {
    exists.value = !!localStorage.getItem(draftSlot)
  } catch {
    error.value = 'Local storage unavailable.'
  }
  open.value = true
}
async function unlock() {
  busy.value = true
  try {
    const shared = [...conversations.value.values()].find((s) => s.vault)?.vault
    const unlocked = await unlockDrafts(localStorage, secret.value)
    const store = shared?.current() ? shared : unlocked
    const old = store.items.get(JSON.stringify([props.client, props.job.ID]))
    if (
      old &&
      (props.state.draft ||
        props.state.outbox.length ||
        props.state.attachments.length)
    )
      throw Error(
        'Clear your current draft before restoring this conversation.',
      )
    if (old) {
      props.state.paused = true
      props.state.draft = old.draft
      props.state.outbox = old.queue
      props.state.attachments = old.attachments
      props.state.keepFiles = !!old.keepFiles
      props.state.sentFiles = old.sentFiles || []
    }
    vault.value = store
    props.state.vault = store
    exists.value = true
    error.value = ''
    open.value = false
  } catch (e) {
    error.value = e.message.startsWith('Clear your')
      ? e.message
      : 'Cannot unlock. Check the passphrase and available storage.'
  } finally {
    busy.value = false
    secret.value = ''
  }
}
function remove() {
  localStorage.removeItem(draftSlot)
  for (const s of conversations.value.values()) {
    s.vault = null
    s.keepFiles = false
    s.sentFiles = []
  }
  vault.value = null
  exists.value = false
  erase.value = false
}
watch(
  () => props.state.vault,
  (v) => (vault.value = v),
  { immediate: true },
)
</script>
<template>
  <q-btn
    flat
    dense
    no-caps
    color="primary"
    :label="vault ? 'Drafts unlocked' : 'Save drafts'"
    @click="show"
  />
  <q-dialog v-model="open" :persistent="busy" @hide="clear">
    <q-card style="width: 420px; max-width: 95vw"
      ><q-card-section>
        <strong>Encrypted drafts on this device</strong>
        <p v-if="!supported">
          Use HTTPS or localhost for encrypted browser storage.
        </p>
        <template v-else>
          <p>
            Save this conversation’s draft, prepared attachments and queue as
            you type. Unlock again after reloading. Restored queues start
            paused. Use the same passphrase for all saved chats on this browser.
          </p>
          <template v-if="vault">
            <q-toggle
              v-model="state.keepFiles"
              label="Save recent sent files encrypted"
              @update:model-value="
                (v) => {
                  if (!v) state.sentFiles = []
                }
              "
            />
            <p v-if="state.keepFiles">
              Keep up to 8 files sent from now on. Select a file to attach it
              again.
            </p>
            <q-btn
              v-for="(file, i) in state.sentFiles"
              :key="i"
              flat
              no-caps
              :label="file.Name"
              @click="reuse(file)"
            />
          </template>
          <q-input
            v-if="!vault"
            type="password"
            dense
            outlined
            label="Draft passphrase"
            v-model="secret"
            hint="At least 12 characters"
            @keydown.enter="secret.length >= 12 && !busy && unlock()"
          />
          <p v-if="error" role="alert">{{ error }}</p>
          <q-btn
            v-if="exists"
            no-caps
            flat
            color="negative"
            :label="
              erase ? 'Confirm deletion of all drafts' : 'Delete saved drafts'
            "
            @click="erase ? remove() : (erase = true)"
          />
        </template> </q-card-section
      ><q-card-actions align="right">
        <q-btn flat no-caps label="Close" v-close-popup />
        <q-btn
          v-if="supported && !vault"
          color="primary"
          no-caps
          :disable="secret.length < 12"
          :loading="busy"
          :label="exists ? 'Unlock drafts' : 'Enable saving'"
          @click="unlock"
        /> </q-card-actions></q-card
  ></q-dialog>
</template>
