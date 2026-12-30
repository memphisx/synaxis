<script setup>
import { ref } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  api: Function,
  client: String,
  session: Object,
  online: Boolean,
})
const busy = ref(false)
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
    <h3>Permission requested · {{ session.Permission.Tool }}</h3>
    <p v-if="session.Permission.CWD">
      Directory · {{ visible(session.Permission.CWD) }}
    </p>
    <pre>{{ visible(session.Permission.Input) }}</pre>
    <p>
      Applies to this request only. Expires at
      {{ new Date(session.Permission.Expires).toLocaleTimeString() }}.
    </p>
    <div class="row q-gutter-sm">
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
        label="Allow once"
        :disable="busy || !online"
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
