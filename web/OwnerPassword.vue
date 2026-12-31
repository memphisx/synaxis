<script setup>
import { ref } from 'vue'
import { apiFetch } from './access.js'
const props = defineProps({ token: String })
const current = ref(''),
  next = ref(''),
  repeat = ref(''),
  error = ref(''),
  busy = ref(false),
  open = ref(false)
function close() {
  current.value = next.value = repeat.value = error.value = ''
  open.value = false
}
async function change() {
  if (busy.value) return
  error.value = ''
  if (next.value !== repeat.value) {
    error.value = 'New passwords do not match.'
    return
  }
  busy.value = true
  try {
    const res = await apiFetch('/auth/password', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Synaxis-Account': '1',
        Authorization: 'Bearer ' + props.token,
      },
      body: JSON.stringify({ Current: current.value, Next: next.value }),
    })
    if (res.status === 204) {
      close()
      location.reload()
      return
    }
    error.value =
      {
        400: 'Choose a different password with at least 12 characters.',
        403: 'Check your current password and sign-in status.',
        429: 'Too many attempts. Wait before trying again.',
        409: 'Account changed. Sign in again and retry.',
      }[res.status] || 'Password change unavailable.'
  } catch {
    error.value =
      'Connection interrupted. Sign in again to check whether your change was saved.'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section>
    <div>
      <h2>Owner password</h2>
      <p>
        Changing your password signs everyone out of Synaxis. Clients and
        running sessions stay connected.
      </p>
    </div>
    <div>
      <q-btn
        v-if="!open"
        flat
        no-caps
        color="primary"
        label="Change password"
        @click="open = true"
      />
      <form v-else @submit.prevent="change">
        <q-input
          dense
          outlined
          label="Current password"
          type="password"
          autocomplete="current-password"
          v-model="current"
          required
          :disable="busy"
        />
        <q-input
          dense
          outlined
          label="New password"
          type="password"
          autocomplete="new-password"
          v-model="next"
          hint="At least 12 characters"
          required
          :disable="busy"
        />
        <q-input
          dense
          outlined
          label="Repeat new password"
          type="password"
          autocomplete="new-password"
          v-model="repeat"
          required
          :disable="busy"
        />
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="row justify-end">
          <q-btn flat no-caps label="Cancel" :disable="busy" @click="close" />
          <q-btn
            no-caps
            color="primary"
            label="Change and sign out"
            type="submit"
            :loading="busy"
            :disable="!current || next.trim().length < 12 || !repeat"
          />
        </div>
      </form>
    </div>
  </section>
</template>
<style scoped>
form {
  display: grid;
  gap: 12px;
  max-width: 440px;
}
</style>
