import test from 'node:test'
import assert from 'node:assert/strict'
import { placement } from './placement.js'
test('placement requires group, tool, profile, availability and spare slots', () => {
  const a = {
    Name: 'A',
    Online: true,
    Tools: ['Codex'],
    Machine: { Profiles: { Codex: ['work'] } },
    Capacity: { Limit: 2, Group: 'lab' },
  }
  const b = { ...a, Name: 'B', Capacity: { ...a.Capacity, Limit: 6 } }
  const pick = () => placement({ a, b }, a, 'Codex', 'work', 1000)?.name
  assert.equal(pick(), 'B')
  for (const changes of [
    { Group: 'prod' },
    { Drain: true },
    { Maintenance: { Start: new Date(0), End: new Date(2000) } },
  ]) {
    b.Capacity = { ...a.Capacity, Limit: 6, ...changes }
    assert.equal(pick(), 'A')
  }
  b.Capacity = { ...a.Capacity, Limit: 6, PerProfile: 1 }
  b.Sessions = [{ Status: 'running', Tool: 'Codex', Profile: 'Work' }]
  assert.equal(pick(), 'A')
  a.Online = false
  assert.equal(pick(), undefined)
  b.Sessions = []
  b.Machine = {}
  assert.equal(pick(), undefined)
})
