import test from 'node:test'
import assert from 'node:assert/strict'
import { harnessOptions } from './harnessOptions.js'

test('only suggest successful model IDs on the selected profile and harness', () => {
  const session = {
    Tool: 'Codex',
    Profile: 'work',
    Status: 'exited',
    OneShot: { Model: 'private' },
  }
  const node = {
    Host: {
      Options: { Codex: { Models: ['demo'], Efforts: ['medium', 'high'] } },
    },
    Sessions: [
      { ...session, Profile: 'other' },
      { ...session, Tool: 'Claude Code' },
      { ...session, Status: 'failed' },
      { ...session, OneShot: { Model: 'demo' } },
      { ...session, OneShot: { Model: 'recent' } },
    ],
  }
  assert.deepEqual(harnessOptions(node, 'Codex', 'work'), {
    models: ['demo'],
    recent: ['recent'],
    efforts: ['Default', 'medium', 'high'],
  })
})
test('old workers retain standard choices, while model-only CLI reports omit effort', () => {
  assert.deepEqual(harnessOptions({}, 'Codex', 'work').efforts, [
    'Default',
    'low',
    'medium',
    'high',
  ])
  assert.deepEqual(
    harnessOptions({ Host: { Options: { Codex: {} } } }, 'Codex', 'work')
      .efforts,
    ['Default'],
  )
  assert.deepEqual(harnessOptions({}, 'Hermes', 'work').efforts, ['Default'])
})

test('catalogue is only offered on the checked profile', () => {
  const n = {
    Check: {
      Profile: 'work',
      Tool: 'Codex',
      State: 'confirmed',
      Models: ['specific'],
    },
  }
  assert.deepEqual(harnessOptions(n, 'Codex', 'work').models, ['specific'])
  assert.deepEqual(harnessOptions(n, 'Codex', 'other').models, [])
  assert.deepEqual(harnessOptions(n, 'Claude Code', 'work').models, [])
})
