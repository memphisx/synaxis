import { reactive, watch } from 'vue'
import { Dark } from 'quasar'
const defaults = {
  theme: 'System',
  connections: true,
  quiet: true,
  exits: true,
  tasks: true,
  pushover: false,
  background: false,
  budgets: false,
  quietHours: false,
  quietStart: '22:00',
  quietEnd: '07:00',
  allowPermissions: true,
}
export const preferences = reactive({ ...defaults })
try {
  const saved = JSON.parse(localStorage.getItem('synaxis.preferences') || '{}')
  for (const key of Object.keys(defaults)) {
    if (typeof saved[key] === typeof defaults[key])
      preferences[key] = saved[key]
  }
} catch {}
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
export const notificationsAvailable =
  window.isSecureContext &&
  'Notification' in window &&
  'serviceWorker' in navigator
export async function toggleNotifications(enabled) {
  preferences.background = false
  if (enabled && notificationsAvailable) {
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
export async function backgroundAlert(destination = 'inbox') {
  if (
    !preferences.background ||
    !notificationsAvailable ||
    !document.hidden ||
    Notification.permission !== 'granted'
  )
    return
  try {
    const registration = await navigator.serviceWorker.getRegistration()
    await registration?.showNotification('Synaxis', {
      body:
        destination === 'approvals'
          ? 'Open Approvals to review a tool request.'
          : destination === 'projects'
            ? 'Open Projects to review budget warnings.'
            : 'Open Inbox to review new activity.',
      icon: '/icon-192.png',
      tag:
        destination === 'approvals'
          ? 'synaxis-approvals'
          : destination === 'projects'
            ? 'synaxis-projects'
            : 'synaxis-inbox',
    })
  } catch {}
}
