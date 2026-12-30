import test from 'node:test'
import assert from 'node:assert/strict'
import { dayKey, usageGroups } from './analytics.js'
test('usage aggregation separates clients, estimates and missing costs', () => {
  const rows = [
    {
      ID: 'one',
      client: 'a',
      Tool: 'Hermes',
      Usage: { Input: 10, EstimatedUSD: 0.03 },
    },
    { ID: 'one', client: 'b', Tool: 'Hermes', Usage: { Input: 5, USD: 0 } },
    { ID: 'two', client: 'a', Tool: 'Hermes' },
  ]
  const [g] = usageGroups(rows, 'Harness')
  assert.deepEqual(g, {
    label: 'Hermes',
    sessions: 3,
    priced: 2,
    measured: 2,
    values: { Input: 15, EstimatedUSD: 0.03, USD: 0 },
  })
  assert.equal(
    usageGroups(rows, 'Workflow', [
      { SessionID: 'one', To: 'b', Workflow: { ID: 'x', Name: 'test' } },
    ]).find((g) => g.label === 'test · x').sessions,
    1,
  )
  assert.equal(dayKey(new Date(2026, 11, 31, 23, 59)), '2026-12-31')
})

test('prior attempts stay attributed to their workflow and project', () => {
  const tasks = [
    {
      To: 'desk',
      SessionID: '',
      Previous: [{ SessionID: 'old' }],
      Workflow: { ID: 'flow', Name: 'Review', ProjectID: 'p' },
    },
  ]
  const rows = [{ client: 'desk', ID: 'old', Usage: { USD: 1 } }]
  assert.equal(usageGroups(rows, 'Workflow', tasks)[0].label, 'Review · flow')
  assert.equal(
    usageGroups(rows, 'Project', tasks, [{ ID: 'p', Name: 'Ship' }])[0].label,
    'Ship · p',
  )
})
