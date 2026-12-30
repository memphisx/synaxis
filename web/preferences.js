import { reactive, watch } from 'vue'
import { Dark } from 'quasar'
const defaults = {
  theme: 'System',
  connections: true,
  quiet: true,
  exits: true,
  tasks: true,
  pushover: false,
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
