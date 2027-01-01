<script setup>
import { computed, ref, watch, onUnmounted } from 'vue'
import { phoneOrigin } from './connections.js'

import { apiFetch } from './access.js'
const props = defineProps({ token: String })
const secure = location.protocol === 'https:'
const grant = ref(''),
  seconds = ref(0),
  pending = ref(false),
  problem = ref('')
let timer
onUnmounted(() => clearInterval(timer))
async function issue(cancel) {
  pending.value = true
  problem.value = ''
  try {
    const response = await apiFetch('/auth/phone-code', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Synaxis-Account': '1',
        Authorization: 'Bearer ' + props.token,
      },
      body: JSON.stringify({ cancel }),
    })
    if (!response.ok) throw Error()
    const { code } = await response.json()
    clearInterval(timer)
    grant.value = code ? code.match(/.{4}/g).join('-') : ''
    if (!code) return
    const until = Date.now() + 120000
    seconds.value = 120
    timer = setInterval(() => {
      seconds.value = Math.max(0, Math.ceil((until - Date.now()) / 1000))
      if (!seconds.value) {
        grant.value = ''
        clearInterval(timer)
      }
    }, 1000)
  } catch {
    problem.value =
      'Could not change the phone code. Any existing code expires within two minutes.'
  } finally {
    pending.value = false
  }
}
const dashboardOrigin = location.origin
const address = ref(dashboardOrigin)
const origin = computed(() => phoneOrigin(address.value))
const image = ref('')
const error = ref('')
const loading = ref(false)
watch(address, () => {
  image.value = error.value = ''
})

async function generate() {
  if (!origin.value || loading.value) return
  const selected = origin.value
  loading.value = true
  error.value = ''
  try {
    const { default: qrcode } = await import('qrcode-generator')
    if (selected !== origin.value) return
    const code = qrcode(0, 'M')
    code.addData(selected, 'Byte')
    code.make()
    image.value = code.createDataURL(6, 24)
  } catch {
    error.value =
      'Could not create a QR code. Check the address or enter it on your phone.'
  } finally {
    loading.value = false
  }
}
</script>
<template>
  <section class="phone-link">
    <div>
      <h2>Open on phone</h2>
      <p>
        Use the control plane address reachable from your phone on the same
        network.
      </p>
    </div>
    <div class="controls">
      <q-input
        dense
        outlined
        type="url"
        v-model="address"
        label="Phone connection URL"
        autocapitalize="off"
        autocomplete="off"
        spellcheck="false"
        @keydown.enter.prevent="generate"
      />
      <p v-if="!origin">
        Enter an HTTP or HTTPS server address without credentials or a path.
        Replace localhost with the server's LAN address.
      </p>
      <p v-else>
        The code contains only <strong>{{ origin }}</strong
        >. Verify the address on your phone before signing in.
      </p>
      <p v-if="error" role="alert">{{ error }}</p>
      <q-btn
        v-if="!image"
        outline
        no-caps
        label="Show QR code"
        :loading="loading"
        :disable="!origin"
        @click="generate"
      />
      <template v-else>
        <img :src="image" alt="Scan to open the control plane" />
        <q-btn flat no-caps label="Hide QR code" @click="image = ''" />
      </template>
      <template v-if="secure && token && origin === dashboardOrigin">
        <p>
          Give one phone owner access. On the phone’s sign-in screen select Use
          a phone code.
        </p>
        <template v-if="grant"
          ><strong>{{ grant }}</strong
          ><span>Expires in {{ seconds }}s</span></template
        >
        <q-btn
          outline
          no-caps
          :loading="pending"
          :label="grant ? 'Cancel phone code' : 'Create phone code'"
          @click="issue(!!grant)"
        />
        <p v-if="problem" role="alert">{{ problem }}</p>
      </template>
    </div>
  </section>
</template>
<style scoped>
.controls {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 6px;
}
.controls > .q-btn {
  justify-self: start;
}
.phone-link {
  overflow-wrap: anywhere;
  min-width: 0;
}
p {
  margin: 0;
}
img {
  max-width: 100%;
  justify-self: center;
  image-rendering: pixelated;
}
</style>
