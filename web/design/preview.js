import { createApp } from 'vue'
import { Quasar, QBtn, QInput, QToggle, QIcon, QSelect, Notify } from 'quasar'
import { EtesianQuasar, etesianQuasarOptions } from '@etesian-design/quasar'
import 'quasar/dist/quasar.css'
import '@etesian-design/tokens/styles/tokens.css'
import '@etesian-design/tokens/styles/base.css'
import '@etesian-design/vue/style.css'
import '@etesian-design/quasar/theme.css'
import '@fontsource/open-sans/latin-400.css'
import '@fontsource/open-sans/latin-600.css'
import '@fontsource/open-sans/latin-700.css'
import Preview from './Preview.vue'
import './review.css'
createApp(Preview)
  .use(
    Quasar,
    etesianQuasarOptions({
      components: { QBtn, QInput, QToggle, QIcon, QSelect },
      plugins: { Notify },
      config: { dark: false },
    }),
  )
  .use(EtesianQuasar, { mode: 'hybrid' })
  .mount('#app')
