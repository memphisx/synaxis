import test from 'node:test'
import assert from 'node:assert/strict'
import { projectSpend, budgetAlerts } from './projectSpend.js'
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

test('budget warnings remember the highest threshold across refresh and reload', () => {
  const check = (usd, previous = new Map(), budget = 10, Archived = false) => {
    const list = [{ ID: 'p', Name: 'Pilot', Archived, BudgetUSD: budget }]
    return budgetAlerts(
      list,
      projectSpend(
        list,
        [task],
        [{ client: 'builder', ID: 'current', Usage: { EstimatedUSD: usd } }],
      ),
      previous,
    )
  }
  for (const amount of [undefined, 7.99])
    assert.equal(check(amount).alerts.length, 0)
  assert.equal(check(10, new Map(), 10, true).alerts.length, 0)
  const first = check(8)
  assert.match(
    first.alerts[0].message,
    /Pilot · Approaching target \(80%, includes estimates\)/,
  )
  const restored = new Map(JSON.parse(JSON.stringify([...first.seen])))
  assert.equal(check(9, restored).alerts.length, 0)
  const reached = check(10, restored)
  assert.match(reached.alerts[0].message, /Target reached/)
  const expired = check(undefined, reached.seen)
  assert.equal(check(8, expired.seen).alerts.length, 0)
  assert.equal(check(11, expired.seen).alerts.length, 0)
  assert.equal(check(11, expired.seen, 12).alerts.length, 1)
  assert.equal(check(11, expired.seen, 0).seen.size, 0)
})
