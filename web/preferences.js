import { reactive, watch, computed, shallowRef } from 'vue'
import { Dark } from 'quasar'
import {
  notificationDefaults,
  backgroundDestination,
} from './notificationRoutes.js'
let saved
try {
  saved = JSON.parse(localStorage.getItem('synaxis.preferences') || '{}')
} catch {}
const defaults = {
  ...notificationDefaults(saved),
  theme: 'System',
  pushover: false,
  background: false,
  quietHours: false,
  quietStart: '22:00',
  quietEnd: '07:00',
  allowPermissions: true,
}
export const preferences = reactive({ ...defaults })
if (saved) {
  for (const key of Object.keys(defaults)) {
    if (typeof saved[key] === typeof defaults[key])
      preferences[key] = saved[key]
  }
}
watch(preferences, () => {
  try {
    localStorage.setItem('synaxis.preferences', JSON.stringify(preferences))
  } catch {}
})
export function syncAppearance() {
  watch(
    () => preferences.theme,
    (mode) => {
      const theme =
        mode === 'Dark' ? 'dark' : mode === 'Light' ? 'light' : 'auto'
      document.documentElement.dataset.hdTheme = theme
      Dark.set(theme === 'auto' ? 'auto' : theme === 'dark')
    },
    { immediate: true },
  )
}
export const phoneChecks = shallowRef('')
export function sendPhoneCheck(action) {
  if (!nativeAlerts.value) throw Error()
  nativeAlerts.value.postMessage('poll:' + action)
}
const nativeAlerts = shallowRef(null)
window.addEventListener('message', (event) => {
  if (
    event.data !== 'synaxis-notifications' ||
    event.source !== null ||
    event.ports?.length !== 1
  )
    return
  nativeAlerts.value?.close()
  nativeAlerts.value = event.ports[0]
  phoneChecks.value = ''
  nativeAlerts.value.onmessage = ({ data }) => {
    if (['poll:on', 'poll:off', 'poll:error'].includes(data))
      phoneChecks.value = data.slice(5)
    if (Object.hasOwn(bodies, data)) location.hash = data
  }
  sendPhoneCheck('status')
})
export const notificationsAvailable = computed(
  () =>
    !!nativeAlerts.value ||
    (window.isSecureContext &&
      'Notification' in window &&
      'serviceWorker' in navigator),
)
export async function toggleNotifications(enabled) {
  preferences.background = false
  if (enabled && nativeAlerts.value) {
    preferences.background = true
    return
  }
  if (enabled && notificationsAvailable.value) {
    try {
      const registration = await navigator.serviceWorker.getRegistration()
      if (
        registration &&
        (await Notification.requestPermission()) === 'granted'
      )
        preferences.background = true
    } catch {}
  }
}
const bodies = {
  clients: 'Open Clients to review sustained resource usage.',
  overview: 'Open Overview to check client connectivity.',
  history: 'Open History to review a finished session.',
  approvals: 'Open Approvals to review a tool request.',
  projects: 'Open Projects to review budget warnings.',
  inbox: 'Open Inbox to review new activity.',
}
export async function backgroundAlert(key) {
  const destination = backgroundDestination(preferences, key)
  if (destination && document.hidden && nativeAlerts.value) {
    nativeAlerts.value.postMessage(destination)
    return
  }
  if (
    !destination ||
    !notificationsAvailable.value ||
    !document.hidden ||
    Notification.permission !== 'granted'
  )
    return
  try {
    const registration = await navigator.serviceWorker.getRegistration()
    await registration?.showNotification('Synaxis', {
      body: bodies[destination],
      icon: '/icon-192.png',
      tag: 'synaxis-' + destination,
    })
  } catch {}
}
