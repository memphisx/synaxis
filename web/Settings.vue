<script setup>
import OperatorMembers from './OperatorMembers.vue'
import { routes } from './notificationRoutes.js'
import { validSchedule } from './quietHours.js'
import PhoneLink from './PhoneLink.vue'
import { Notify } from 'quasar'
import {
  preferences,
  notificationsAvailable,
  toggleNotifications,
} from './preferences.js'
defineProps({ ownerToken: String, view: String, pushover: Boolean })
defineEmits(['view'])
async function background(enabled) {
  await toggleNotifications(enabled)
  if (enabled && !preferences.background)
    Notify.create('Check browser permissions and service worker availability.')
}
</script>
<template>
  <div class="settings-page">
    <h1>Settings</h1>
    <OperatorMembers v-if="ownerToken" :token="ownerToken" />
    <section>
      <small>APPEARANCE</small>
      <q-select
        outlined
        label="Theme"
        :options="['System', 'Light', 'Dark']"
        v-model="preferences.theme"
      />
      <q-select
        outlined
        label="Preferred session view"
        :options="['Terminal', 'Chat']"
        :model-value="view"
        @update:model-value="(v) => $emit('view', v)"
      />
      <p>
        Preferences apply to this browser. Switching between Chat and Terminal
        also updates the preferred view.
      </p>
    </section>
    <section>
      <small>DASHBOARD NOTIFICATIONS</small>
      <q-toggle
        v-for="[key, label] in routes"
        :key="key"
        :label="label"
        v-model="preferences[key]"
      />
      <p>
        While connected, warn at 80% and 100% of active project targets. Totals
        use retained runs with reported or estimated prices.
      </p>
      <q-toggle
        :model-value="preferences.background && notificationsAvailable"
        :disable="!notificationsAvailable"
        label="Background notifications"
        @update:model-value="background"
      />
      <p>
        {{
          notificationsAvailable
            ? 'Requires a running browser tab or installed app. Only a generic activity notice is shown.'
            : 'Use HTTPS or localhost in a supported browser for background notifications.'
        }}
      </p>
      <div
        v-if="preferences.background && notificationsAvailable"
        class="routes"
        role="group"
        aria-label="Background events"
      >
        <p>
          Choose which events reach this device when the dashboard is hidden.
          These choices are independent of dashboard pop-ups.
        </p>
        <q-toggle
          v-for="[key, label] in routes"
          :key="key"
          :label="label"
          :aria-label="'Background · ' + label"
          v-model="preferences[key + 'Background']"
        />
      </div>
      <small>QUIET HOURS</small>
      <q-toggle label="Mute scheduled hours" v-model="preferences.quietHours" />
      <template v-if="preferences.quietHours">
        <q-input
          outlined
          stack-label
          type="time"
          label="Mute from"
          v-model="preferences.quietStart"
        />
        <q-input
          outlined
          stack-label
          type="time"
          label="Resume at"
          v-model="preferences.quietEnd"
        />
        <p v-if="!validSchedule(preferences)" role="alert">
          Choose two different times to start muting alerts.
        </p>
        <q-toggle
          label="Allow tool permission requests during quiet hours"
          v-model="preferences.allowPermissions"
        />
        <p>
          Uses this device’s local time every day. Muted pop-ups and background
          notifications are skipped. Inbox and server alerts stay active.
        </p>
      </template>
      <small>PUSHOVER</small>
      <q-toggle
        label="Watch new sessions by default"
        :disable="!pushover"
        v-model="preferences.pushover"
      />
      <p>
        {{
          pushover
            ? 'Review the exit alert toggle before starting a session. Existing watches stay unchanged.'
            : 'Configure Pushover or an exit webhook on the control plane to enable exit alerts.'
        }}
      </p>
    </section>
    <PhoneLink />
  </div>
</template>
<style scoped>
.settings-page {
  grid-column: 1/-1;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr));
  gap: 20px;
  align-items: start;
}
h1 {
  grid-column: 1/-1;
}
section,
.routes {
  display: grid;
  gap: 14px;
}
</style>
