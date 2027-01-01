import { createApp } from 'vue'
import {
  Quasar,
  QMenu,
  QList,
  QItem,
  ClosePopup,
  QDialog,
  QCard,
  QCardSection,
  QCardActions,
  QCheckbox,
  QBtn,
  QToggle,
  QInput,
  QSelect,
  QField,
  Notify,
} from 'quasar'
import { EtesianQuasar, etesianQuasarOptions } from '@etesian-design/quasar'
import 'quasar/dist/quasar.css'
import '@etesian-design/tokens/styles/tokens.css'
import '@etesian-design/tokens/styles/base.css'
import '@etesian-design/vue/style.css'
import '@etesian-design/quasar/theme.css'
import '@xterm/xterm/css/xterm.css'
import '@fontsource/open-sans/latin-400.css'
import '@fontsource/open-sans/latin-600.css'
import '@fontsource/open-sans/latin-700.css'
import App from './App.vue'

createApp(App)
  .use(
    Quasar,
    etesianQuasarOptions({
      directives: { ClosePopup },
      components: {
        QMenu,
        QList,
        QItem,
        QDialog,
        QCard,
        QCardSection,
        QCardActions,
        QCheckbox,
        QBtn,
        QToggle,
        QInput,
        QSelect,
        QField,
      },
      plugins: { Notify },
    }),
  )
  .use(EtesianQuasar, { mode: 'hybrid' })
  .mount('#app')

if (
  import.meta.env.PROD &&
  'serviceWorker' in navigator &&
  window.isSecureContext
) {
  navigator.serviceWorker
    .register('/sw.js')
    .catch(() => console.warn('Offline shell unavailable'))
  navigator.serviceWorker.addEventListener('message', ({ data }) => {
    if (
      [
        'overview',
        'clients',
        'history',
        'projects',
        'inbox',
        'approvals',
      ].includes(data)
    )
      location.hash = data
  })
}
