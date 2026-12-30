import { usageValue } from './usage.js'
// A retained session belongs to its client, even when another client reused its ID.
export function projectSpend(projects, tasks, rows) {
  const totals = new Map(
    projects.map(({ ID, BudgetUSD, EnforceBudget }) => [
      ID,
      {
        budget: BudgetUSD || 0,
        ...(EnforceBudget ? { enforced: true } : {}),
        linked: 0,
        priced: 0,
        omitted: 0,
        reported: 0,
        estimated: 0,
        estimates: 0,
      },
    ]),
  )
  const sessions = new Map(
    rows.map((r) => [JSON.stringify([r.client, r.ID]), r.Usage]),
  )
  const seen = new Set()
  for (const task of tasks) {
    const id = task.Workflow?.ProjectID
    const total = totals.get(id)
    if (!total) continue
    total.omitted += task.OlderAttempts || 0
    for (const run of [...(task.Previous || []), task]) {
      if (!run.SessionID) continue
      const key = JSON.stringify([task.To, run.SessionID])
      if (seen.has(key)) continue
      seen.add(key)
      total.linked++
      const usage = sessions.get(key)
      const reported = usageValue(usage, 'USD')
      const estimate = usageValue(usage, 'EstimatedUSD')
      if (reported !== undefined) total.reported += reported
      else if (estimate !== undefined) {
        total.estimated += estimate
        total.estimates++
      } else continue
      total.priced++
    }
  }
  for (const total of totals.values()) {
    total.spend = total.reported + total.estimated
    const ratio =
      total.budget && total.priced ? total.spend / total.budget : null
    total.percent = ratio === null ? null : Math.floor(ratio * 100 + 1e-9)
    total.warning =
      total.percent >= 100
        ? 'Target reached'
        : total.percent >= 80
          ? 'Approaching target'
          : ''
  }
  return totals
}

// Remember only the highest threshold for each project's current target.
export function budgetAlerts(projects, totals, previous) {
  const alerts = []
  const seen = new Map()
  for (const { ID, Name, Archived } of projects) {
    const total = totals.get(ID)
    if (!total?.budget) continue
    const prior = previous.get(ID)
    const highest = prior?.budget === total.budget ? prior.level : 0
    const level = total.percent >= 100 ? 100 : total.percent >= 80 ? 80 : 0
    if (Archived || level <= highest) {
      if (highest) seen.set(ID, prior)
      continue
    }
    seen.set(ID, { budget: total.budget, level })
    alerts.push({
      id: ID,
      message:
        Name +
        ' · ' +
        total.warning +
        ' (' +
        total.percent +
        '%' +
        (total.estimates ? ', includes estimates' : '') +
        ')',
    })
  }
  return { alerts, seen }
}
