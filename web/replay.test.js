import test from 'node:test'
import assert from 'node:assert/strict'
import { mergeReplay } from './replay.js'

test('structured replay survives overlapping reconnect snapshots without repeating text', () => {
  const prior = { OneShot: {}, Offset: 0, Output: 'x'.repeat(70000) + 'abc' }
  const frame = { OneShot: {}, Offset: 70000 }
  assert.equal(mergeReplay(prior, frame, 'abc').Output, prior.Output)
  assert.deepEqual(mergeReplay(prior, frame, 'abcdef'), {
    Offset: 0,
    Output: prior.Output + 'def',
  })
  assert.deepEqual(mergeReplay(prior, frame, 'xyz'), {
    Offset: 70000,
    Output: 'xyz',
  })
  assert.equal(
    mergeReplay(prior, { ...frame, Offset: 70005 }, 'gap').Output,
    'gap',
  )
  assert.equal(
    mergeReplay(prior, { ...frame, Profile: 'other' }, 'abc').Output,
    'abc',
  )
})
test('terminal and chat retain different byte windows and preserve the end offset', () => {
  for (const OneShot of [null, {}]) {
    const size = OneShot ? 262144 : 32768
    const prior = { OneShot, Offset: 5, Output: 'a'.repeat(size) }
    const frame = { OneShot, Offset: size + 5 }
    const next = mergeReplay(prior, frame, 'xyz')
    assert.equal(next.Output.length, size)
    assert.equal(next.Offset, 8)
    assert.ok(next.Output.endsWith('xyz'))
  }
})
