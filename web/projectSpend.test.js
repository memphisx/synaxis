import test from 'node:test'
import assert from 'node:assert/strict'
import { projectSpend } from './projectSpend.js'
import { usageGroups } from './analytics.js'
import { usageSummary, usageText } from './usage.js'

const projects = [{ ID: 'p', BudgetUSD: 10 }]
const task = {
  Workflow: { ProjectID: 'p' },
  To: 'builder',
  SessionID: 'current',
  Previous: [{ SessionID: 'retry' }, { SessionID: 'expired' }],
  OlderAttempts: 2,
}
const rows = [
  { client: 'builder', ID: 'current', Usage: { USD: 6, EstimatedUSD: 10 } },
  { client: 'builder', ID: 'retry', Usage: { EstimatedUSD: 2 } },
]
test('usage totals agree across project cards, reports and analytics', () => {
  const total = projectSpend(
    projects,
    [task],
    [...rows, { client: 'other', ID: 'retry', Usage: { USD: 50 } }],
  ).get('p')
  assert.deepEqual(total, {
    budget: 10,
    linked: 3,
    priced: 2,
    omitted: 2,
    reported: 6,
    estimated: 2,
    estimates: 1,
    spend: 8,
    percent: 80,
    warning: 'Approaching target',
  })
  const [group] = usageGroups(rows, 'Project', [task], projects)
  assert.deepEqual(group.values, { USD: 6, EstimatedUSD: 2 })
  assert.equal(usageText(group.values), usageSummary(rows).text)
  assert.equal(usageSummary(rows).priced, 2)
})
test('missing prices, free runs and spending targets stay distinct', () => {
  const total = (Usage) =>
    projectSpend(
      projects,
      [task],
      [{ client: 'builder', ID: 'current', Usage }],
    ).get('p')
  assert.equal(total({}).percent, null)
  assert.equal(total({ USD: 0, EstimatedUSD: 9 }).percent, 0)
  assert.equal(total({ USD: -1, EstimatedUSD: 10 }).warning, 'Target reached')
  assert.equal(total({ USD: 7.999 }).warning, '')
  assert.equal(total({ USD: 12 }).percent, 120)
})
