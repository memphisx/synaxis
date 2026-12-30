import test from 'node:test'
import assert from 'node:assert/strict'
import { notificationBatch } from './notificationBatch.js'
import { notificationDefaults } from './notificationRoutes.js'

function capture(overrides = {}) {
  const settings = { ...notificationDefaults(), ...overrides }
  const batch = notificationBatch(settings, new Date(2026, 0, 1, 23))
  const messages = [],
    background = [],
    pages = []
  function flush() {
    batch.flush(
      ({ message, actions }) => {
        messages.push(message)
        actions[0].handler()
      },
      (key) => background.push(key),
      (page) => pages.push(page),
    )
  }
  return { ...batch, flush, messages, background, pages }
}

test('groups one snapshot by category and prioritizes permission reviews', () => {
  const result = capture()
  result.add('connections', 'Atlas reconnected')
  for (let i = 0; i < 50; i++) result.add('exits', 'Session ' + i)
  result.add('permissions', 'Atlas')
  result.add('permissions', 'Zephyr')
  result.flush()
  result.flush()
  assert.deepEqual(result.messages, [
    '2 tool permission requests',
    '50 sessions ended',
    'Atlas reconnected',
  ])
  assert.deepEqual(result.background, ['permissions', 'exits', 'connections'])
  assert.deepEqual(result.pages, ['Approvals', 'History', 'Overview'])
})

test('quiet hours allow only the configured exception', () => {
  const result = capture({
    quietHours: true,
    quietStart: '22:00',
    quietEnd: '07:00',
    allowPermissions: true,
  })
  result.add('quiet', 'quiet session')
  result.add('permissions', 'Please review')
  result.flush()
  assert.deepEqual(result.messages, ['Please review'])
  assert.deepEqual(result.background, ['permissions'])
})

test('dashboard preferences and task inbox delivery remain independent', () => {
  const result = capture({ exits: false })
  result.add('tasks', 'One')
  result.add('tasks', 'Two')
  result.add('exits', 'Session ended')
  result.flush()
  assert.deepEqual(result.messages, ['2 task updates'])
  assert.deepEqual(result.pages, ['Inbox'])
  assert.deepEqual(result.background, ['exits'])
})
