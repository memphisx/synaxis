import test from 'node:test'
import assert from 'node:assert/strict'
import { alertsAllowed } from './quietHours.js'

const schedule = {
  quietHours: true,
  quietStart: '22:30',
  quietEnd: '07:15',
  allowPermissions: true,
}
function allowed(hour, minute, overrides = {}, permission = false) {
  return alertsAllowed(
    { ...schedule, ...overrides },
    permission,
    new Date(2026, 0, 1, hour, minute),
  )
}
test('overnight quiet hours include the start and exclude the end in local time', () => {
  assert.equal(allowed(22, 29), true)
  assert.equal(allowed(22, 30), false)
  assert.equal(allowed(0, 0), false)
  assert.equal(allowed(7, 14), false)
  assert.equal(allowed(7, 15), true)
})
test('same-day quiet hours and permission exception', () => {
  const day = { quietStart: '06:00' }
  assert.equal(allowed(5, 59, day), true)
  assert.equal(allowed(6, 0, day), false)
  assert.equal(allowed(7, 15, day), true)
  assert.equal(allowed(6, 0, day, true), true)
  assert.equal(allowed(6, 0, { ...day, allowPermissions: false }, true), false)
})
test('disabled and incomplete schedules never silence alerts', () => {
  assert.equal(allowed(23, 0, { quietHours: false }), true)
  for (const quietStart of ['07:15', '24:00', '12:60', '', null])
    assert.equal(allowed(23, 0, { quietStart }), true)
})
