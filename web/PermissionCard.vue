<script setup>
import { ref, computed, onUnmounted } from 'vue'
import { Notify } from 'quasar'
import { createPatch } from 'diff'
import ChangePreview from './ChangePreview.vue'
const action = computed(() => {
  const p = props.session.Permission
  if (
    props.session.Tool !== 'Synaxis' ||
    !['EditFile', 'RunTest'].includes(p.Tool)
  )
    return
  try {
    const data = JSON.parse(p.Input)
    if (p.Tool === 'RunTest')
      return {
        suite: data.suite,
        command: data.argv.map((x) => JSON.stringify(x)).join(' '),
      }
    const patch = createPatch(
      data.file,
      data.before,
      data.after,
      'Current',
      'Proposed',
      { timeout: 150, maxEditLength: 3000 },
    )
    if (patch) return { file: data.file, patch }
  } catch {}
  return { invalid: true }
})
const props = defineProps({
  api: Function,
  client: String,
  session: Object,
  online: Boolean,
})
const busy = ref(false)
const answer = ref('')
const picks = ref([])
const share = computed(() => {
  if (
    props.session.Tool !== 'Synaxis' ||
    props.session.Permission.Tool !== 'ShareFile'
  )
    return
  try {
    const { file, model, send_to } = JSON.parse(props.session.Permission.Input)
    if ([file, model, send_to].every((v) => typeof v === 'string' && v))
      return {
        file: visible(file),
        model: visible(model),
        destination: visible(send_to),
      }
  } catch {
    return
  }
})
const question = computed(() => props.session.Permission.Question)
const reply = computed(() =>
  props.session.Permission.Multiple ? picks.value : answer.value.trim(),
)
const now = ref(Date.now())
const timer = setInterval(() => {
  now.value = Date.now()
}, 1000)
onUnmounted(() => clearInterval(timer))
const remaining = computed(() => {
  const seconds = Math.ceil(
    (Date.parse(props.session.Permission.Expires) - now.value) / 1000,
  )
  return seconds > 0
    ? Math.floor(seconds / 60) +
        'm ' +
        String(seconds % 60).padStart(2, '0') +
        's left'
    : 'Check expiry on the client'
})
function visible(text) {
  return text.replace(
    /[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u2028-\u202e\u2066-\u2069\ufeff]/g,
    (c) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'),
  )
}
async function decide(Input) {
  const s = props.session
  if (busy.value || !props.online || !s.Permission) return
  busy.value = true
  try {
    await props.api({
      Action: 'permission',
      Node: props.client,
      ID: s.ID,
      RequestID: s.Permission.ID,
      Input,
    })
  } catch {
    busy.value = false
    Notify.create(
      'Request unavailable. Check the live session before retrying.',
    )
  }
}
</script>
<template>
  <section class="permission" aria-label="Tool permission">
    <small
      >{{ client }} · {{ session.Tool }} / {{ session.Profile }} ·
      {{ session.ID.slice(-8) }}</small
    >
    <h3 v-if="question">Hermes has a question</h3>
    <h3 v-else-if="share">Share {{ share.file }} with {{ share.model }}?</h3>
    <h3 v-else-if="action?.file">Apply this edit to {{ action.file }}?</h3>
    <h3 v-else-if="action?.suite">Run {{ action.suite }}?</h3>
    <h3 v-else>Permission requested · {{ session.Permission.Tool }}</h3>
    <p v-if="session.Permission.CWD">
      Directory · {{ visible(session.Permission.CWD) }}
    </p>
    <p v-if="share">
      The worker will send the contents of this file to {{ share.destination }}.
      Only approve if the file is safe to share with this provider.
    </p>
    <ChangePreview v-else-if="action?.patch" :text="action.patch" />
    <template v-else-if="action?.suite">
      <pre>{{ visible(action.command) }}</pre>
      <p>
        Tests run project code with the client user’s permissions. Only the
        outcome goes to the provider.
      </p>
    </template>
    <p v-else-if="action?.invalid">
      Cannot show the complete proposed edit. Deny this request.
    </p>
    <pre v-else>{{ visible(session.Permission.Input) }}</pre>
    <p>
      Applies to this request only. Expires at
      {{ new Date(session.Permission.Expires).toLocaleTimeString() }}.
    </p>
    <p v-if="!online" role="status">
      Client offline. Waiting for a fresh request.
    </p>
    <p v-else>{{ remaining }}</p>
    <template v-if="question">
      <div v-if="session.Permission.Choices?.length" class="column">
        <template v-for="choice in session.Permission.Choices" :key="choice">
          <q-checkbox
            v-if="session.Permission.Multiple"
            v-model="picks"
            :val="choice"
            :label="visible(choice)"
          />
          <q-radio
            v-else
            v-model="answer"
            :val="choice"
            :label="visible(choice)"
          />
        </template>
      </div>
      <q-input
        v-else
        v-model="answer"
        outlined
        dense
        label="Your answer"
        maxlength="1000"
      />
      <div class="row q-gutter-sm">
        <q-btn
          flat
          no-caps
          label="Skip"
          :disable="busy || !online"
          @click="decide('deny')"
        />
        <q-btn
          color="primary"
          no-caps
          label="Send answer"
          :disable="!reply.length || busy || !online"
          @click="decide(JSON.stringify(reply))"
        />
      </div>
    </template>
    <div v-else class="row q-gutter-sm">
      <q-btn
        outline
        no-caps
        label="Deny"
        :disable="busy || !online"
        @click="decide('deny')"
      />
      <q-btn
        color="primary"
        no-caps
        :label="
          action?.file
            ? 'Apply edit'
            : action?.suite
              ? 'Run tests'
              : 'Allow once'
        "
        :disable="busy || !online || action?.invalid"
        @click="decide('allow')"
      />
      <span v-if="busy" role="status">Awaiting client…</span>
    </div>
  </section>
</template>
<style scoped>
.permission {
  margin: 12px 0;
  padding: 16px;
  border-radius: 14px;
  border: 1px solid var(--hd-c-link);
  background: var(--hd-c-surface);
  overflow-wrap: anywhere;
}
h3 {
  font: 600 17px/1.5 var(--hd-font-family-base);
  margin: 8px 0;
  letter-spacing: normal;
}
.permission .q-btn {
  min-height: 44px;
  min-width: 100px;
}
pre {
  white-space: pre-wrap;
  overflow: auto;
  max-height: 300px;
  background: var(--hd-c-pressed);
  padding: 10px;
  border-radius: 8px;
  direction: ltr;
}
</style>
