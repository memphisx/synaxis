import test from 'node:test'
import assert from 'node:assert/strict'
import { defaultLayout, readLayouts } from './dashboard.js'
test('dashboard preferences recover from malformed or obsolete browser data', () => {
  assert.deepEqual(readLayouts('{'), { views: [], active: '' })
  const data = readLayouts(
    JSON.stringify({
      views: [
        null,
        { name: '' },
        { name: 'Focus', quiet: true, chart: 'bad', extra: 123 },
        { name: 'Focus' },
      ],
      active: 'Deleted',
    }),
  )
  assert.deepEqual(data, {
    active: '',
    views: [{ ...defaultLayout, name: 'Focus', quiet: true }],
  })
})
