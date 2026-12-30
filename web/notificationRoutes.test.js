import test from 'node:test'
import assert from 'node:assert/strict'
import {
  notificationDefaults,
  backgroundDestination,
  tracksBudget,
} from './notificationRoutes.js'

test('upgrades preserve previously muted background categories', () => {
  const settings = {
    ...notificationDefaults({ tasks: false, quiet: false, budgets: true }),
    background: true,
  }
  assert.equal(settings.permissions, true)
  for (const key of ['permissions', 'tasks', 'quiet', 'connections', 'exits'])
    assert.equal(backgroundDestination(settings, key), undefined)
  assert.equal(backgroundDestination(settings, 'budgets'), 'projects')
})
test('background delivery uses independent switches and a master control', () => {
  const settings = {
    ...notificationDefaults(),
    background: true,
    connections: false,
    connectionsBackground: true,
    exitsBackground: true,
    tasksBackground: false,
  }
  assert.equal(backgroundDestination(settings, 'connections'), 'overview')
  assert.equal(backgroundDestination(settings, 'exits'), 'history')
  assert.equal(backgroundDestination(settings, 'permissions'), 'approvals')
  assert.equal(backgroundDestination(settings, 'quiet'), 'inbox')
  assert.equal(backgroundDestination(settings, 'tasks'), undefined)
  assert.equal(
    backgroundDestination({ ...settings, background: false }, 'permissions'),
    undefined,
  )
  assert.equal(
    backgroundDestination({ ...settings, unknownBackground: true }, 'unknown'),
    undefined,
  )
})
test('budget history is requested only for enabled channels', () => {
  const settings = { ...notificationDefaults(), background: true }
  assert.equal(tracksBudget(settings), false)
  settings.budgetsBackground = true
  assert.equal(tracksBudget(settings), true)
  settings.background = false
  assert.equal(tracksBudget(settings), false)
  settings.budgets = true
  assert.equal(tracksBudget(settings), true)
})
