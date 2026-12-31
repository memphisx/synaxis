<script setup>
import { ref, onMounted } from 'vue'
import { apiFetch } from './access.js'
const props = defineProps({ token: String })
const status = ref(null),
  action = ref(''),
  code = ref(''),
  saved = ref(false),
  setup = ref(null)
onMounted(async () => {
  try {
    const res = await apiFetch('/auth/status', { cache: 'no-store' })
    if (res.ok) status.value = await res.json()
  } catch {}
})
async function configure() {
  action.value = status.value.factor ? 'disable' : 'enable'
  open.value = true
  if (action.value === 'disable') return
  busy.value = true
  try {
    const res = await apiFetch('/auth/enrollment', {
      method: 'POST',
      headers: {
        Authorization: 'Bearer ' + props.token,
        'X-Synaxis-Account': '1',
      },
    })
    if (!res.ok) throw Error()
    const data = await res.json()
    const { default: qr } = await import('qrcode-generator')
    const img = qr(0, 'M')
    img.addData(data.uri, 'Byte')
    img.make()
    setup.value = { ...data, image: img.createDataURL(4, 16) }
  } catch {
    error.value = 'Cannot prepare the authenticator. Cancel and try again.'
  } finally {
    busy.value = false
  }
}
const current = ref(''),
  next = ref(''),
  repeat = ref(''),
  error = ref(''),
  busy = ref(false),
  open = ref(false)
function close() {
  current.value = next.value = repeat.value = error.value = ''
  setup.value = null
  action.value = code.value = ''
  saved.value = false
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
      body: JSON.stringify({
        Current: current.value,
        Next: next.value,
        Action: action.value,
        Code: code.value.trim(),
        Secret: setup.value?.secret,
        Recovery: setup.value?.recovery,
      }),
    })
    if (res.status === 204) {
      close()
      location.reload()
      return
    }
    error.value =
      {
        400: 'Choose a different password with at least 12 characters.',
        403: 'Check your password and use a fresh code if two-step verification is enabled.',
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
      <q-btn
        v-if="!open && status && !status.legacy"
        flat
        no-caps
        color="primary"
        :label="
          status.factor
            ? 'Disable two-step verification'
            : 'Set up authenticator'
        "
        @click="configure"
      />
      <form v-if="open" @submit.prevent="change">
        <p v-if="action === 'enable'">
          Use a trusted connection. Scan this code in your authenticator and
          save the recovery code separately. All dashboards will sign out.
        </p>
        <p v-if="action === 'disable'">
          Turn off two-step verification for the owner and sign out all
          dashboards.
        </p>
        <template v-if="setup">
          <img
            :src="setup.image"
            alt="Authenticator setup code"
            style="max-width: 100%"
          />
          <details>
            <summary>Manual setup key</summary>
            <code>{{ setup.secret }}</code>
          </details>
          <strong>Recovery code</strong><code>{{ setup.recovery }}</code>
          <q-checkbox label="I saved my recovery code" v-model="saved" />
        </template>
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
          v-if="status?.factor || action"
          dense
          outlined
          label="Authenticator code"
          type="password"
          autocomplete="one-time-code"
          inputmode="numeric"
          maxlength="6"
          v-model="code"
          required
        />
        <template v-if="!action">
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
        </template>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="row justify-end">
          <q-btn flat no-caps label="Cancel" :disable="busy" @click="close" />
          <q-btn
            no-caps
            color="primary"
            :label="
              action === 'enable'
                ? 'Enable and sign out'
                : action === 'disable'
                  ? 'Disable and sign out'
                  : 'Change and sign out'
            "
            type="submit"
            :loading="busy"
            :disable="
              !current ||
              (action
                ? action === 'enable' && (!setup || !saved)
                : next.trim().length < 12 || !repeat)
            "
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
