import test from 'node:test'
import assert from 'node:assert/strict'
import { recording } from './recording.js'
test('recording preserves streamed Unicode and resize order without input events', () => {
  const rec = recording(100, 30, 100)
  const bytes = new TextEncoder().encode('🌍')
  assert.equal(rec.write(bytes.slice(0, 2), 100, 30, 110), true)
  assert.equal(rec.empty, true)
  assert.equal(rec.write(bytes.slice(2), 80, 30, 220), true)
  assert.deepEqual(
    rec
      .export()
      .trim()
      .split('\n')
      .map((line) => JSON.parse(line)),
    [
      { version: 2, width: 100, height: 30 },
      [0.12, 'r', '80x30'],
      [0.12, 'o', '🌍'],
    ],
  )
})
test('recording bounds encoded size and drops incomplete events', () => {
  const rec = recording(80, 30, 0, 80)
  assert.equal(rec.write(new Uint8Array(500), 80, 30, 100), false)
  assert.equal(rec.empty, true)
})
