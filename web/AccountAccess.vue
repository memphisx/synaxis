<script setup>
import { apiFetch } from './access.js'
import { ref, onMounted, onUnmounted } from 'vue'
const secure = location.protocol === 'https:'
const pair = ref('')
const emit = defineEmits(['connect'])
const status = ref(null),
  mode = ref(''),
  busy = ref(false),
  problem = ref('')
const challenged = ref(false),
  code = ref('')
const username = ref(''),
  password = ref(''),
  confirm = ref(''),
  operator = ref('')
function choose(next) {
  challenged.value = false
  pair.value = ''
  mode.value = next
  problem.value =
    code.value =
    password.value =
    confirm.value =
    operator.value =
      ''
}
async function check() {
  if (busy.value) return
  busy.value = true
  try {
    const response = await apiFetch('/auth/status', { cache: 'no-store' })
    if (!response.ok) throw Error()
    const result = await response.json()
    if (typeof result.setup !== 'boolean') throw Error()
    status.value = result
    choose(result.setup ? 'setup' : 'login')
    const returned = new URLSearchParams(location.search).get('synaxis_return')
    if (returned) {
      history.replaceState(null, '', location.pathname + location.hash)
      try {
        if (returned !== '1' || !result.oidc) throw Error()
        const r = await apiFetch('/auth/oidc/finish', {
          method: 'POST',
          headers: { 'X-Synaxis-Account': '1' },
        })
        if (!r.ok) throw Error()
        const account = await r.json()
        if (!account.token) throw Error()
        emit('connect', account.token, account.role)
      } catch {
        problem.value =
          'Could not verify your identity. Try again or sign in with your password.'
      }
    }
  } catch {
    status.value = null
    problem.value =
      'Cannot reach the control plane. Check your connection and try again.'
  } finally {
    busy.value = false
  }
}
async function submit() {
  if (busy.value) return
  if (mode.value === 'key') {
    emit('connect', operator.value)
    return
  }
  if (mode.value === 'setup' && password.value !== confirm.value) {
    problem.value = 'Passwords do not match.'
    return
  }
  busy.value = true
  problem.value = ''
  try {
    const headers = {
      'Content-Type': 'application/json',
      'X-Synaxis-Account': '1',
    }
    if (status.value.legacy && mode.value === 'setup')
      headers.Authorization = 'Bearer ' + operator.value
    const response = await apiFetch('/auth/' + mode.value, {
      method: 'POST',
      headers,
      body: JSON.stringify({
        Pair: pair.value,
        Username: username.value.trim(),
        Password: password.value,
        Code: code.value,
      }),
    })
    if (response.status === 428) {
      challenged.value = true
      return
    }
    if (response.status === 409) {
      busy.value = false
      await check()
      problem.value = 'Account setup changed. Please sign in again.'
      return
    }
    if (!response.ok) {
      problem.value =
        {
          400: 'Enter a username and a password of at least 12 characters.',
          401:
            mode.value === 'phone-connect'
              ? 'Pairing failed. Create a new phone code in Settings and try again.'
              : mode.value === 'setup'
                ? 'Check your existing operator key.'
                : challenged.value
                  ? 'Check your credentials. Use a fresh authenticator code.'
                  : 'Check your username and password.',
          429: 'Too many attempts. Wait a moment and try again.',
        }[response.status] || 'Account service unavailable. Try again.'
      return
    }
    const result = await response.json()
    if (!result.token) throw Error()
    code.value = password.value = confirm.value = operator.value = ''
    emit('connect', result.token, result.role)
  } catch {
    problem.value = 'Could not reach the control plane. Try again.'
  } finally {
    busy.value = false
  }
}
function retry() {
  if (!status.value) check()
}
onMounted(() => {
  check()
  window.addEventListener('online', retry)
})
onUnmounted(() => window.removeEventListener('online', retry))
</script>
<template>
  <small>SYNAXIS</small>
  <template v-if="!status">
    <h1>{{ busy ? 'Connecting…' : 'Connection unavailable' }}</h1>
    <q-btn v-if="!busy" no-caps outline label="Try again" @click="check" />
  </template>
  <form v-else @submit.prevent="submit">
    <h1>
      {{
        mode === 'setup'
          ? 'Create your account'
          : mode === 'login'
            ? 'Sign in'
            : mode === 'phone-connect'
              ? 'Pair this phone'
              : 'Operator key access'
      }}
    </h1>
    <p v-if="mode === 'setup'">
      This account will manage all clients and sessions on this control plane.
    </p>
    <template v-if="mode === 'phone-connect'">
      <p>On your signed-in dashboard, open Settings and create a phone code.</p>
      <q-input
        outlined
        label="Phone code"
        v-model="pair"
        required
        autocomplete="off"
        spellcheck="false"
        maxlength="19"
      />
      <q-input
        v-if="challenged"
        autofocus
        outlined
        label="Authenticator code"
        inputmode="numeric"
        autocomplete="one-time-code"
        v-model="code"
        required
        maxlength="6"
      />
    </template>
    <template v-else-if="mode !== 'key'">
      <q-input
        outlined
        label="Username"
        autocomplete="username"
        v-model="username"
        required
        maxlength="128"
        autocapitalize="off"
        spellcheck="false"
      />
      <q-input
        outlined
        type="password"
        label="Password"
        :autocomplete="mode === 'setup' ? 'new-password' : 'current-password'"
        v-model="password"
        required
        :hint="mode === 'setup' ? 'Use at least 12 characters.' : undefined"
      />
      <template v-if="challenged">
        <q-input
          autofocus
          outlined
          label="Authenticator or recovery code"
          autocomplete="one-time-code"
          type="password"
          v-model="code"
          required
          maxlength="32"
        />
        <small
          >Use a fresh six-digit code. A recovery code turns off two-step
          verification and signs out other dashboards.</small
        >
      </template>
      <q-input
        v-if="mode === 'setup'"
        outlined
        type="password"
        label="Confirm password"
        autocomplete="new-password"
        v-model="confirm"
        required
      />
    </template>
    <template v-if="status.legacy && (mode === 'setup' || mode === 'key')">
      <p v-if="mode === 'setup'">
        This installation already has an operator key. Enter it once to confirm
        ownership and set up password sign-in.
      </p>
      <q-input
        outlined
        type="password"
        label="Operator key"
        autocomplete="off"
        v-model="operator"
        required
      />
    </template>
    <q-btn
      color="primary"
      unelevated
      no-caps
      type="submit"
      :loading="busy"
      :label="
        mode === 'setup'
          ? 'Create account'
          : mode === 'key'
            ? 'Connect'
            : 'Sign in'
      "
    />
    <q-btn
      v-if="secure && (mode === 'login' || mode === 'phone-connect')"
      flat
      no-caps
      type="button"
      :disable="busy"
      :label="mode === 'login' ? 'Use a phone code' : 'Use password'"
      @click="choose(mode === 'login' ? 'phone-connect' : 'login')"
    />
    <q-btn
      v-if="status.oidc && mode === 'login' && !challenged"
      flat
      no-caps
      href="/auth/oidc/start"
      label="Continue with single sign-on"
      :disable="busy"
    />
    <q-btn
      v-if="status.legacy"
      flat
      no-caps
      type="button"
      :disable="busy"
      :label="
        mode !== 'key'
          ? 'Use operator key'
          : status.setup
            ? 'Create an account'
            : 'Use password'
      "
      @click="choose(mode !== 'key' ? 'key' : status.setup ? 'setup' : 'login')"
    />
  </form>
  <p v-if="problem" role="alert" class="text-negative">{{ problem }}</p>
</template>
<style scoped>
form {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr);
}
form h1,
form p {
  margin-bottom: 0;
}
</style>
