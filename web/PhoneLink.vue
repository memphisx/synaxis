<script setup>
import { computed, ref, watch } from 'vue'
import { phoneOrigin } from './connections.js'

const address = ref(location.origin)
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
