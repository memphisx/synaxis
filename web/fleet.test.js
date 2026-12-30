import test from 'node:test'
import assert from 'node:assert/strict'
import { fleetSnapshot } from './fleet.js'

const live = { ID: 'a', Status: 'running', RSS: 1536 }
const nodes = {
  desk: {
    Name: 'desk',
    Online: true,
    Sessions: [live, { ...live, ID: 'b' }, { ...live, ID: 'c', Status: 'failed' }],
    Activity: { b: { Attention: true }, c: { Attention: true } },
  },
  remote: { Name: 'remote', Online: false, Sessions: [live] },
  idle: { Name: 'idle', Online: true, Sessions: null },
}

test('prioritizes quiet live sessions and excludes stale and finished usage', () => {
  const fleet = fleetSnapshot(nodes, true)
  assert.equal(fleet.online, 2)
  assert.equal(fleet.clients.length, 3)
  assert.equal(fleet.memory, 3)
  assert.equal(fleet.quiet, 1)
  assert.deepEqual(fleet.sessions.map(row => row.session.ID), ['b', 'a'])
})

test('disconnection preserves client names without reporting stale live sessions', () => {
  const fleet = fleetSnapshot(nodes, false)
  assert.equal(fleet.clients.length, 3)
  assert.equal(fleet.online, 0)
  assert.equal(fleet.sessions.length, 0)
  assert.equal(fleet.quiet, 0)
})
