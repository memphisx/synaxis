import { build } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath } from 'node:url'
import { writeFileSync, mkdirSync } from 'node:fs'
const root = fileURLToPath(new URL('.', import.meta.url))
const journeys = process.argv.includes('--journeys')
const entry = journeys ? 'journeys.html' : 'index.html'
const { output } = await build({
  root,
  configFile: false,
  plugins: [vue()],
  build: {
    rollupOptions: { input: root + entry },
    write: false,
    assetsInlineLimit: Infinity,
    cssCodeSplit: false,
  },
})
const css = output.find((x) => x.fileName.endsWith('.css')).source
const js = output.find((x) => x.type === 'chunk').code
const html = output
  .find((x) => x.fileName === entry)
  .source.replace(/<link [^>]*>/g, '')
  .replace(/<script [^>]*><\/script>/g, '')
  .replace('</head>', () => '<style>' + css + '</style></head>')
  .replace(
    '</body>',
    () =>
      '<script type="module">' +
      js.replace(/<\/script/gi, '<\\/script') +
      '</script></body>',
  )
mkdirSync(root + 'dist', { recursive: true })
writeFileSync(
  root + (journeys ? 'dist/Journeys.html' : 'dist/Synaxis.html'),
  html,
)
