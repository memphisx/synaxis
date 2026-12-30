import { usageValue } from './usage.js'
// A retained session belongs to its client, even when another client reused its ID.
export function projectSpend(projects, tasks, rows) {
  const totals = new Map(
    projects.map(({ ID, BudgetUSD }) => [
      ID,
      {
        budget: BudgetUSD || 0,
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
