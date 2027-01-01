<script setup>
import AccessHistory from './AccessHistory.vue'
import AndroidChecks from './AndroidChecks.vue'
import BrowserPush from './BrowserPush.vue'
import OwnerPassword from './OwnerPassword.vue'
import SystemHealth from './SystemHealth.vue'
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
defineProps({
  nodes: Object,
  connected: Boolean,
  ownerToken: String,
  view: String,
  pushover: Boolean,
})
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
    <section>
      <div>
        <h2>Appearance</h2>
        <p>
          These preferences apply to this browser. Switching views in a session
          also updates your preference.
        </p>
      </div>
      <div class="fields">
        <div role="group" aria-label="Theme">
          <b>Theme</b>
          <div class="switches">
            <button
              v-for="t in ['System', 'Light', 'Dark']"
              :key="t"
              :aria-pressed="preferences.theme === t"
              @click="preferences.theme = t"
            >
              {{ t }}
            </button>
          </div>
        </div>
        <div role="group" aria-label="Preferred session view">
          <b>Preferred session view</b>
          <div class="switches">
            <button
              v-for="v in ['Terminal', 'Chat']"
              :key="v"
              :aria-pressed="view === v"
              @click="$emit('view', v)"
            >
              {{ v }}
            </button>
          </div>
        </div>
      </div>
    </section>
    <section>
      <div>
        <h2>Dashboard notifications</h2>
        <p>
          Choose which events appear while connected. Budget warnings use
          reported or estimated costs and trigger at 80% and 100% of a project
          target.
        </p>
      </div>
      <div class="events">
        <q-toggle
          dense
          left-label
          v-for="[key, label] in routes"
          :key="key"
          :label="label"
          v-model="preferences[key]"
        />
      </div>
    </section>
    <section>
      <div>
        <h2>Background notifications</h2>
        <p>
          {{
            notificationsAvailable
              ? 'Requires a running browser tab or installed app. Only a generic activity notice is shown.'
              : 'Use HTTPS or localhost in a supported browser for background notifications.'
          }}
        </p>
      </div>
      <div>
        <q-toggle
          dense
          left-label
          :model-value="preferences.background && notificationsAvailable"
          :disable="!notificationsAvailable"
          label="Enable on this device"
          @update:model-value="background"
        />
        <div
          v-if="preferences.background && notificationsAvailable"
          class="events"
          role="group"
          aria-label="Background events"
        >
          <p>
            Choose which events reach this device when the dashboard is hidden.
            These choices are independent of dashboard pop-ups.
          </p>
          <q-toggle
            dense
            left-label
            v-for="[key, label] in routes"
            :key="key"
            :label="label"
            :aria-label="'Background · ' + label"
            v-model="preferences[key + 'Background']"
          />
        </div>
      </div>
    </section>
    <section>
      <div>
        <h2>Quiet hours</h2>
        <p>
          Mute dashboard and background notifications on a daily schedule in
          local time. Inbox and server alerts stay active.
        </p>
      </div>
      <div>
        <q-toggle
          dense
          left-label
          label="Mute scheduled hours"
          v-model="preferences.quietHours"
        />
        <template v-if="preferences.quietHours">
          <div class="fields">
            <q-input
              dense
              outlined
              stack-label
              type="time"
              label="Mute from"
              v-model="preferences.quietStart"
            />
            <q-input
              dense
              outlined
              stack-label
              type="time"
              label="Resume at"
              v-model="preferences.quietEnd"
            />
          </div>
          <p v-if="!validSchedule(preferences)" role="alert">
            Choose two different times to start muting alerts.
          </p>
          <q-toggle
            dense
            left-label
            label="Allow tool permission requests during quiet hours"
            v-model="preferences.allowPermissions"
          />
        </template>
      </div>
    </section>
    <section>
      <div>
        <h2>Exit alerts</h2>
        <p>
          {{
            pushover
              ? 'Review the exit alert toggle before starting a session. Existing watches stay unchanged.'
              : 'Configure Web Push, Pushover or an exit webhook on the control plane to enable exit alerts.'
          }}
        </p>
      </div>
      <div>
        <q-toggle
          dense
          left-label
          label="Watch new sessions by default"
          :disable="!pushover"
          v-model="preferences.pushover"
        />
      </div>
    </section>
    <AndroidChecks v-if="ownerToken" :token="ownerToken" />
    <BrowserPush v-if="ownerToken" :token="ownerToken" />
    <SystemHealth
      v-if="ownerToken"
      :token="ownerToken"
      :nodes="nodes"
      :connected="connected"
    />
    <AccessHistory v-if="ownerToken" :token="ownerToken" />
    <OwnerPassword v-if="ownerToken" :token="ownerToken" />
    <OperatorMembers v-if="ownerToken" :token="ownerToken" />
    <PhoneLink :token="ownerToken" />
  </div>
</template>
<style scoped>
.settings-page {
  grid-column: 1/-1;
  min-width: 0;
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 10px;
}
.settings-page h1 {
  margin: 0 0 3px;
}
.settings-page > section {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 24px;
  padding: 14px 16px;
  align-items: start;
  border-radius: 12px;
}
.settings-page :deep(h2) {
  font-size: 16px;
  line-height: 1.4;
  margin: 0 0 4px;
}
.settings-page :deep(p) {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--muted);
  max-width: 58ch;
}
.settings-page :deep([role='alert']) {
  color: var(--q-negative);
}
.settings-page :deep(section > div) {
  min-width: 0;
  overflow-wrap: anywhere;
}
.fields,
.events {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 24px;
}
.events p {
  grid-column: 1/-1;
}
.q-toggle {
  width: 100%;
  min-height: 34px;
  justify-content: space-between;
  gap: 10px;
  font-size: 14px;
}
@container (max-width:900px) {
  .settings-page > section {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    padding: 12px;
  }
}
@container (max-width:570px) {
  .events,
  .fields {
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
}
.switches {
  display: flex;
  gap: 3px;
  background: var(--hd-c-bg);
  border-radius: 10px;
  padding: 3px;
  margin-top: 5px;
}
.switches button {
  flex: 1;
  background: none;
  border: none;
  font: inherit;
  font-size: 14px;
  cursor: pointer;
  color: inherit;
  padding: 6px 3px;
  border-radius: 8px;
}
.switches button:hover {
  background: var(--tint);
}
.switches button[aria-pressed='true'] {
  background: var(--hd-c-surface);
  box-shadow: 0 1px 4px #0002;
  color: var(--hd-c-link);
  font-weight: 600;
}
</style>
