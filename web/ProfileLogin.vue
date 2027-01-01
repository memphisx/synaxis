<script setup>
import { ref, onBeforeUnmount, computed, nextTick } from 'vue'
const props = defineProps({
  api: Function,
  client: String,
  tool: String,
  profile: String,
  disabled: Boolean,
  linked: String,
})
const insecure =
  location.protocol === 'http:' &&
  !['localhost', '127.0.0.1', '[::1]'].includes(location.hostname)
const open = ref(false),
  state = ref(''),
  code = ref(''),
  screen = ref(),
  link = ref('')
const active = computed(() => ['starting', 'running'].includes(state.value))
const action = computed(() =>
  props.tool === 'Hermes' ? 'Configure provider' : 'Sign in to ' + props.tool,
)
const messages = {
  starting: 'Starting on the client…',
  running: 'Follow the provider instructions below.',
  failed:
    'The provider could not complete sign-in. Check the client’s CLI installation and profile permissions.',
  cancelled: 'Sign-in ended. Start again to retry.',
  keychain:
    'Claude could not save the login in macOS Keychain. Check the client’s macOS login session and Keychain access.',
  lost: 'The connection to this sign-in was lost. Check the profile status before retrying.',
  complete: 'Provider setup completed.',
  checking: 'Checking that the provider saved the session…',
  confirmed: 'Signed in. The provider confirmed this profile is ready.',
  unconfirmed:
    'Authorization finished, but the provider could not confirm a saved session. Check this profile before starting work.',
  unavailable:
    'Authorization finished. The provider could not report its sign-in status.',
  expired: 'The provider code expired. Start again to get a new code.',
  network:
    'The provider could not be reached. Check connectivity on the client and try again.',
  permissions:
    'The provider could not access its profile. Check the directory permissions for the service user.',
}
let timer,
  term,
  id = '',
  offset = 0,
  generation = 0
function request(Operation, Input = '', ID = id) {
  return props.api({
    Action: 'profile-login',
    Operation,
    ID,
    Node: props.client,
    Tool: props.tool,
    Profile: props.profile,
    Input,
  })
}
function clear() {
  clearTimeout(timer)
  term?.dispose()
  term = null
  code.value = link.value = ''
  offset = 0
}
function close() {
  generation++
  if (id && active.value) request('cancel').catch(() => {})
  id = ''
  open.value = false
  clear()
}
onBeforeUnmount(close)
function fail(g) {
  if (g !== generation) return
  close()
  state.value = 'lost'
  open.value = true
}
function links() {
  if (!term) return
  const b = term.buffer.active
  let text = ''
  for (let i = 0; i < b.length; i++) {
    const line = b.getLine(i)
    text += (line.isWrapped ? '' : '\n') + line.translateToString(true)
  }
  for (const match of text.matchAll(/https:\/\/[^\s<>"']+/g)) {
    try {
      const url = new URL(match[0])
      const roots =
        props.tool === 'Claude Code'
          ? ['claude.ai', 'anthropic.com', 'claude.com']
          : ['openai.com', 'chatgpt.com']
      if (
        !url.username &&
        !url.password &&
        roots.some(
          (root) => url.hostname === root || url.hostname.endsWith('.' + root),
        )
      )
        link.value = url.href
    } catch {}
  }
}
async function poll(g) {
  try {
    const frame = JSON.parse(await request('poll'))
    if (g !== generation) return
    state.value = frame.State
    if (frame.State === 'complete' && frame.Verification) {
      clear()
      state.value = messages[frame.Verification]
        ? frame.Verification
        : 'complete'
      if (frame.Verification === 'checking')
        timer = setTimeout(() => poll(g), 500)
      return
    }
    if (!active.value) {
      clear()
      return
    }
    if (frame.Output) {
      const data = Uint8Array.from(atob(frame.Output), (c) => c.charCodeAt(0))
      if (data.length > offset) {
        term.write(data.subarray(offset), links)
        offset = data.length
      }
    }
    timer = setTimeout(() => poll(g), 500)
  } catch {
    fail(g)
  }
}
let pending = Promise.resolve()
function send(input) {
  if (state.value !== 'running' || !input) return
  const g = generation
  pending = pending
    .then(() => {
      if (g === generation && active.value) return request('input', input)
    })
    .catch(() => fail(g))
}
function submit() {
  send(code.value + '\r')
  code.value = ''
}
async function begin() {
  clear()
  id = ''
  const g = ++generation
  state.value = 'starting'
  open.value = true
  try {
    const { Terminal } = await import('./sessionTerminal.js')
    await nextTick()
    if (g !== generation) return
    term = new Terminal({
      cols: 100,
      rows: 30,
      scrollback: 160,
      fontSize: 13,
      fontFamily: 'Menlo,monospace',
      theme: { background: '#101e29' },
      disableStdin: props.tool !== 'Hermes',
    })
    term.open(screen.value)
    if (props.tool === 'Hermes') term.onData(send)
    const flow = await request('begin')
    if (g !== generation) {
      request('cancel', '', flow).catch(() => {})
      return
    }
    id = flow
    poll(g)
  } catch {
    fail(g)
  }
}
</script>
<template>
  <q-btn
    color="primary"
    no-caps
    :disable="disabled"
    :label="action"
    @click="begin"
  />
  <q-dialog :model-value="open" persistent @update:model-value="close">
    <q-card class="login-card">
      <q-card-section>
        <small>{{ client }} · {{ profile }}</small>
        <h2>{{ action }}</h2>
        <p role="status">{{ messages[state] }}</p>
        <p v-if="state === 'keychain'">
          On {{ client }}, unlock the login keychain for the macOS user running
          Synaxis. Keep that user signed in, then retry here. Never enter your
          Mac password in this dialog.
        </p>
        <q-btn
          v-if="
            !active && !['complete', 'checking', 'confirmed'].includes(state)
          "
          no-caps
          color="primary"
          :disable="disabled"
          label="Try sign-in again"
          @click="begin"
        />
        <template v-if="active">
          <p v-if="insecure" class="text-negative">
            HTTP sends sign-in prompts and replies unencrypted. Use a trusted
            network or HTTPS.
          </p>
          <p v-if="linked">
            This changes the account used by the linked profile on {{ client }}.
          </p>
          <p v-if="tool !== 'Hermes'">
            Complete authorization in your browser. Only enter your password on
            the provider’s site.
          </p>
          <p v-else>
            Use the keyboard in the provider terminal to choose a model and
            account.
          </p>
          <a
            v-if="link"
            :href="link"
            target="_blank"
            rel="noopener noreferrer"
            referrerpolicy="no-referrer"
            >Open {{ tool }} authorization ↗</a
          >
          <div
            ref="screen"
            class="login-screen"
            aria-label="Provider instructions"
          ></div>
          <form v-if="tool === 'Claude Code'" @submit.prevent="submit">
            <q-input
              outlined
              dense
              type="password"
              autocomplete="off"
              maxlength="4095"
              v-model="code"
              label="Authorization code"
            />
            <q-btn
              no-caps
              color="primary"
              type="submit"
              :disable="!code || state !== 'running'"
              label="Submit code"
            />
          </form>
        </template>
      </q-card-section>
      <q-card-actions align="right"
        ><q-btn
          no-caps
          flat
          color="primary"
          :label="active ? 'Cancel sign-in' : 'Close'"
          @click="close"
      /></q-card-actions>
    </q-card>
  </q-dialog>
</template>
<style scoped>
.login-card {
  width: 860px;
  max-width: 94vw;
  padding: 8px;
}
h2 {
  font-size: 22px;
  line-height: 1.3;
  margin: 6px 0 12px;
}
.login-screen {
  background: #101e29;
  overflow: auto;
  padding: 12px;
  border-radius: 12px;
  margin: 16px 0;
  max-height: 40dvh;
}
.login-screen :deep(.xterm) {
  width: max-content;
  min-width: 100%;
}
form {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
form .q-field {
  flex: 1;
  min-width: 185px;
}
a {
  font-weight: 600;
  color: var(--hd-c-link);
}
</style>
