<script setup>
import { ref, watch, onUnmounted, computed } from 'vue'
import { Notify } from 'quasar'
const props = defineProps({
  api: Function,
  node: Object,
  tool: String,
  profile: String,
  known: Boolean,
  archived: Boolean,
  busy: Boolean,
})
const emit = defineEmits(['select'])
const next = ref(''),
  operation = ref(''),
  request = ref(''),
  error = ref('')
const canRename = computed(
  () =>
    /^[a-zA-Z0-9_-]{1,48}$/.test(next.value) &&
    next.value.toLowerCase() !== props.profile.toLowerCase(),
)
let timeout
onUnmounted(() => clearTimeout(timeout))
watch(
  () => props.node.ProfileResult,
  (result) => {
    if (!request.value || result?.Request !== request.value) return
    clearTimeout(timeout)
    request.value = ''
    error.value = result.Error
    if (error.value) return
    Notify.create('Profile updated on ' + props.node.Name)
    if (operation.value === 'rename') emit('select', next.value)
    operation.value = ''
  },
)
function cancelEdit() {
  operation.value = ''
  error.value = ''
}
async function submit(action) {
  if (request.value || props.busy) return
  error.value = ''
  operation.value = action
  request.value = Array.from(crypto.getRandomValues(new Uint32Array(3))).join(
    '-',
  )
  timeout = setTimeout(() => {
    request.value = ''
    error.value =
      'No confirmation received. Check the profile list before retrying.'
  }, 12000)
  try {
    await props.api({
      Action: 'edit-profile',
      ID: request.value,
      Node: props.node.Name,
      Tool: props.tool,
      Profile: props.profile,
      Operation: action,
      NewName: action === 'rename' ? next.value : '',
    })
  } catch (e) {
    clearTimeout(timeout)
    request.value = ''
    error.value = e.message
  }
}
</script>
<template>
  <div class="q-mb-md">
    <p v-if="error" role="alert" class="text-negative">{{ error }}</p>
    <p v-if="busy">
      Close active sessions and finish sign-in checks before moving this
      profile.
    </p>
    <q-btn
      v-else-if="archived"
      no-caps
      color="primary"
      label="Restore profile"
      :loading="!!request"
      @click="submit('restore')"
    />
    <q-btn
      v-else-if="!known"
      no-caps
      outline
      color="primary"
      label="Create profile"
      :loading="!!request"
      @click="submit('create')"
    />
    <template v-else>
      <div class="row q-gutter-sm">
        <q-btn
          flat
          dense
          no-caps
          color="primary"
          label="Rename profile"
          :disable="!!request"
          @click="operation = 'rename'"
        />
        <q-btn
          flat
          dense
          no-caps
          label="Archive profile"
          :disable="!!request"
          @click="operation = 'archive'"
        />
      </div>
      <template v-if="operation === 'rename' || operation === 'archive'">
        <p>
          Moving this profile ends chat continuation for its existing sessions.
          History and scheduled jobs keep the old name. Close other local tools
          using the profile first.
        </p>
        <q-input
          v-if="operation === 'rename'"
          outlined
          dense
          label="New profile name"
          v-model="next"
          maxlength="48"
          :disable="!!request"
        />
        <p v-else>
          Archive {{ profile }} on {{ node.Name }}? Its files and sign-in data
          stay on the client until restored or removed locally.
        </p>
        <q-btn
          no-caps
          color="primary"
          :label="'Confirm ' + operation"
          :loading="!!request"
          :disable="operation === 'rename' && !canRename"
          @click="submit(operation)"
        />
        <q-btn
          no-caps
          flat
          label="Cancel"
          :disable="!!request"
          @click="cancelEdit"
        />
      </template>
    </template>
  </div>
</template>
