<script setup>
import { ref, onMounted } from 'vue'
import { apiFetch } from './access.js'
const props = defineProps({ token: String })
const state = ref(null),
  busy = ref(false),
  error = ref(''),
  confirmClear = ref(false)
const supported =
  window.isSecureContext &&
  'Notification' in window &&
  'PushManager' in window &&
  'serviceWorker' in navigator
let manager, subscription
const removing = ref(''),
  confirmForget = ref(false)
async function request(Action, Subscription, Device) {
  const res = await apiFetch('/auth/push', {
    method: 'POST',
    headers: {
      Authorization: 'Bearer ' + props.token,
      'X-Synaxis-Account': '1',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ Action, Subscription, Device }),
  })
  if (res.status === 204) return null
  if (res.status === 409)
    throw Error(
      'This server already has 12 browsers. Remove unused registrations first.',
    )
  if (!res.ok)
    throw Error(
      'Unable to update browser registrations. Check the connection and try again.',
    )
  return res.json()
}
async function update(action, device) {
  confirmForget.value = false
  removing.value = ''
  busy.value = true
  error.value = ''
  confirmClear.value = false
  try {
    if (action === 'status') {
      if (supported) {
        manager = (await navigator.serviceWorker.getRegistration())?.pushManager
        subscription = await manager?.getSubscription()
      }
      state.value = await request(action, subscription)
      return
    }
    if (action === 'enable') {
      if ((await Notification.requestPermission()) !== 'granted')
        throw Error(
          'Allow notifications in your browser settings and try again.',
        )
      const key = Uint8Array.from(
        atob(state.value.key.replace(/-/g, '+').replace(/_/g, '/')),
        (c) => c.charCodeAt(0),
      )
      if (
        subscription &&
        !sameKey(subscription.options.applicationServerKey, key)
      ) {
        await subscription.unsubscribe()
        subscription = null
      }
      subscription = await manager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: key,
      })
    }
    const next = await request(action, subscription, device)
    if (!next) throw Error('Web Push is no longer configured.')
    state.value = next
    if (['clear', 'disable'].includes(action) && subscription) {
      await subscription.unsubscribe()
      subscription = null
    }
  } catch (e) {
    error.value = e.message || 'Unable to change notifications.'
  } finally {
    busy.value = false
  }
}
function sameKey(existing, key) {
  const bytes = new Uint8Array(existing)
  return bytes.length === key.length && bytes.every((v, i) => key[i] === v)
}
onMounted(() => update('status'))
</script>
<template>
  <section v-if="state || error">
    <div>
      <h2>Web Push</h2>
      <p>
        Receive watched exits, budget alerts and host warnings even with the
        dashboard closed. These server alerts continue after sign-out and ignore
        this browser’s quiet hours.
      </p>
    </div>
    <div>
      <template v-if="state">
        <p role="status">
          {{ state.count }} registered
          {{ state.count === 1 ? 'browser' : 'browsers' }} ·
          {{ state.enabled ? 'On here' : 'Off here' }}
        </p>
        <q-btn
          v-if="manager"
          dense
          flat
          no-caps
          color="primary"
          :disable="busy"
          :label="state.enabled ? 'Disable on this browser' : 'Enable Web Push'"
          @click="update(state.enabled ? 'disable' : 'enable')"
        />
        <p v-else>
          Open the dashboard over HTTPS in a browser with Web Push support.
        </p>
        <details v-if="state.devices?.length || state.receipts?.length">
          <summary>Browsers and delivery history</summary>
          <div v-for="id in state.devices" :key="id" class="device">
            <span
              >{{ state.here === id ? 'This browser' : 'Browser' }} ·
              {{ id.slice(-8) }}</span
            >
            <template v-if="state.here !== id">
              <q-btn
                v-if="removing !== id"
                flat
                dense
                no-caps
                :disable="busy"
                label="Remove"
                @click="removing = id"
              />
              <template v-else>
                <q-btn
                  flat
                  dense
                  no-caps
                  color="negative"
                  label="Confirm removal"
                  @click="update('remove', id)"
                />
                <q-btn
                  flat
                  dense
                  no-caps
                  label="Cancel"
                  @click="removing = ''"
                />
              </template>
            </template>
          </div>
          <q-btn
            flat
            dense
            no-caps
            color="primary"
            :loading="busy"
            label="Refresh deliveries"
            @click="update('status')"
          />
          <p v-if="!state.receipts?.length">No delivery attempts yet.</p>
          <template v-else>
            <p>Accepted means the push service received the notice.</p>
            <ol aria-label="Push delivery history" tabindex="0">
              <li v-for="(r, i) in state.receipts" :key="i">
                {{ r.Event }} · {{ r.Outcome }}
                <small
                  >{{ r.Device.slice(-8) }} ·
                  {{ new Date(r.At).toLocaleString() }}</small
                >
              </li>
            </ol>
            <q-btn
              v-if="!confirmForget"
              flat
              dense
              no-caps
              :disable="busy"
              label="Clear delivery history"
              @click="confirmForget = true"
            />
            <template v-else>
              <p>Clear past attempts and keep all registered browsers?</p>
              <q-btn
                flat
                dense
                no-caps
                color="negative"
                label="Clear history"
                @click="update('forget')"
              />
              <q-btn
                flat
                dense
                no-caps
                label="Cancel"
                @click="confirmForget = false"
              />
            </template>
          </template>
        </details>
        <template v-if="state.count">
          <q-btn
            flat
            dense
            no-caps
            :disable="busy"
            v-if="!confirmClear"
            label="Remove all browsers"
            @click="confirmClear = true"
          />
          <template v-else>
            <p>
              Stop Web Push on every device and clear delivery history? Each
              browser must opt in again.
            </p>
            <q-btn
              flat
              dense
              no-caps
              color="negative"
              label="Confirm removal"
              @click="update('clear')"
            />
            <q-btn
              flat
              dense
              no-caps
              label="Cancel"
              @click="confirmClear = false"
            />
          </template>
        </template>
      </template>
      <template v-if="error"
        ><p role="alert">{{ error }}</p>
        <q-btn
          flat
          dense
          no-caps
          label="Check again"
          :disable="busy"
          @click="update('status')"
      /></template>
    </div>
  </section>
</template>

<style scoped>
summary {
  cursor: pointer;
  color: var(--link);
  padding: 6px 0;
}
.device {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
ol {
  list-style: none;
  max-height: 17rem;
  overflow: auto;
  padding: 0;
}
li {
  border-top: 1px solid var(--line);
  padding: 5px 0;
}
small {
  display: block;
  color: var(--muted);
}
</style>
