import test from 'node:test'
import assert from 'node:assert/strict'
import { fleetSnapshot, fleetCounts, readFleetCounts } from './fleet.js'

const live = { ID: 'a', Status: 'running', RSS: 1536 }
const nodes = {
  desk: {
    Name: 'desk',
    Online: true,
    Sessions: [
      live,
      { ...live, ID: 'b' },
      { ...live, ID: 'c', Status: 'failed' },
    ],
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
  assert.deepEqual(
    fleet.sessions.map((row) => row.session.ID),
    ['b', 'a'],
  )
})

test('disconnection preserves client names without reporting stale live sessions', () => {
  const fleet = fleetSnapshot(nodes, false)
  assert.equal(fleet.clients.length, 3)
  assert.equal(fleet.online, 0)
  assert.equal(fleet.sessions.length, 0)
  assert.equal(fleet.quiet, 0)
})

test('per-client usage sums only running sessions and keeps offline usage unknown', () => {
  const desk = {
    Name: 'desk',
    Online: true,
    Sessions: [
      { ...live, CPU: 75 },
      { ...live, ID: 'b', CPU: 55 },
      { ...live, ID: 'c', CPU: 80, Status: 'stopped' },
    ],
  }
  const { clients } = fleetSnapshot({ desk, remote: nodes.remote }, true)
  assert.deepEqual(clients[0].usage, { cpu: 130, memory: 3 })
  assert.equal(clients[1].usage, null)
})

test('offline summaries keep only aggregate counts and validate stored values', () => {
  const fleet = fleetSnapshot(nodes, true)
  const saved = fleetCounts(fleet, 123456)
  assert.deepEqual(saved, {
    savedAt: 123456,
    clients: 3,
    online: 2,
    running: 2,
    quiet: 1,
  })
  assert.deepEqual(
    readFleetCounts(JSON.stringify({ ...saved, name: 'private' })),
    saved,
  )
  for (const raw of [
    '{',
    'null',
    ...[
      { online: 4 },
      { running: 0 },
      { quiet: -1 },
      { savedAt: 'yesterday' },
      { clients: 2.5 },
    ].map((v) => JSON.stringify({ ...saved, ...v })),
  ])
    assert.equal(readFleetCounts(raw), null)
})

import { diagnosticSnapshot } from './fleet.js'
test('client diagnostic export omits identity, workspace, profile and session content', () => {
  const node = {
    Name: 'private',
    ClientBuild: 'private',
    Machine: { OS: 'private', Profiles: { Codex: ['private'] } },
    Host: { Versions: { Codex: 'private', Hermes: '2.1.0' } },
    Sessions: [{ Status: 'running', Output: 'private', WorkDir: 'private' }],
    Capacity: { Group: 'private', Limit: 3 },
  }
  const report = diagnosticSnapshot(node, true)
  assert.equal(report.running, 1)
  assert.equal(report.providers[2].version, '2.1.0')
  assert.doesNotMatch(JSON.stringify(report), /private/)
})
