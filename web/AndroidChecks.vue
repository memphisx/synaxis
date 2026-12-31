<script setup>
import { ref } from 'vue'
import { apiFetch } from './access.js'
import { phoneChecks, sendPhoneCheck } from './preferences.js'
const props = defineProps({ token: String })
const busy = ref(false)
const failure = ref('')
async function toggle() {
  busy.value = true
  failure.value = ''
  try {
    if (phoneChecks.value === 'on') return sendPhoneCheck('stop')
    const response = await apiFetch('/auth/mobile-alerts', {
      method: 'POST',
      headers: {
        Authorization: 'Bearer ' + props.token,
        'X-Synaxis-Account': '1',
      },
    })
    if (!response.ok) throw Error()
    const { key, since } = await response.json()
    if (!/^mobile_[\w-]{43}$/.test(key) || !Number.isSafeInteger(since))
      throw Error()
    sendPhoneCheck(JSON.stringify({ key, since }))
  } catch {
    failure.value =
      'Could not update background checks. Check your connection and sign-in.'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section v-if="phoneChecks">
    <div>
      <h2>Android background checks</h2>
      <p>
        Check for watched exits and session failures while the app is closed.
        Android schedules checks about every 15 minutes and may delay them.
        Checks end when you sign out, your sign-in expires or the phone
        restarts.
      </p>
      <p v-if="failure || phoneChecks === 'error'" role="alert">
        {{ failure || 'Android could not schedule checks. Try again.' }}
      </p>
    </div>
    <q-btn
      no-caps
      color="primary"
      :loading="busy"
      :label="
        phoneChecks === 'on'
          ? 'Stop background checks'
          : 'Enable background checks'
      "
      @click="toggle"
    />
  </section>
</template>
