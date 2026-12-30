import test from 'node:test'
import assert from 'node:assert/strict'
import { parseDefaults, profileDefaults } from './profileDefaults.js'

const draft = {
  Description: 'Review',
  Model: 'demo/review',
  Effort: 'Default',
  Color: 'None',
  MemoryMiB: '2048',
  CPUPercent: '',
}
test('profile settings parse numeric fields, preserving blank defaults', () => {
  assert.deepEqual(parseDefaults(draft), {
    Description: 'Review',
    Model: 'demo/review',
    Effort: '',
    Color: '',
    MemoryMiB: 2048,
    CPUPercent: 0,
  })
  for (const invalid of [
    { Description: '🌊'.repeat(61) },
    { CPUPercent: '1.1' },
    { MemoryMiB: '16777217' },
    { CPUPercent: '-50' },
    { Model: '--help' },
  ]) {
    assert.equal(parseDefaults({ ...draft, ...invalid }), undefined)
  }
})
test('profile defaults stay scoped to an explicit harness and profile', () => {
  const node = { Machine: { Defaults: { Codex: { review: draft } } } }
  assert.equal(profileDefaults(node, 'Codex', 'review'), draft)
  assert.equal(profileDefaults(node, 'Codex', 'constructor'), undefined)
  assert.equal(profileDefaults(node, 'Hermes', 'review'), undefined)
})
