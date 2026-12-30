import vue from '@vitejs/plugin-vue'
import { readFileSync } from 'node:fs'
import { createHash } from 'node:crypto'

export default {
  plugins: [
    vue(),
    {
      name: 'synaxis-shell',
      apply: 'build',
      enforce: 'post',
      generateBundle(_, bundle) {
        const files = Object.keys(bundle)
          .filter(
            (name) => name.startsWith('assets/') && !name.endsWith('.map'),
          )
          .sort()
        const icons = [
          'manifest.webmanifest',
          'synaxis.svg',
          'icon-192.png',
          'icon-512.png',
        ]
        const version = createHash('sha256')
          .update(JSON.stringify(files))
          .update(readFileSync('index.html'))
        for (const icon of icons) version.update(readFileSync('public/' + icon))
        const shell = ['/', ...[...files, ...icons].map((name) => '/' + name)]
        this.emitFile({
          type: 'asset',
          fileName: 'sw.js',
          source: readFileSync('worker.js', 'utf8')
            .replace('__SHELL__', JSON.stringify(shell))
            .replace(
              '__VERSION__',
              JSON.stringify(version.digest('hex').slice(0, 16)),
            ),
        })
      },
    },
  ],
}
