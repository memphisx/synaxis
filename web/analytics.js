import { usageValue } from './usage.js'
// Dates follow the operator's local calendar, including DST transitions.
export function dayKey(date) {
  const d = new Date(date)
  return [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, '0'),
    String(d.getDate()).padStart(2, '0'),
  ].join('-')
}
export function usageGroups(rows, dimension, tasks = [], projects = []) {
  const links = new Map(
    tasks
      .filter((t) => t.Workflow)
      .flatMap((t) =>
        [...(t.Previous || []), t]
          .filter((run) => run.SessionID)
          .map((run) => [JSON.stringify([t.To, run.SessionID]), t.Workflow]),
      ),
  )
  const catalog = new Map(projects.map((p) => [p.ID, p]))
  const groups = new Map()
  for (const row of rows) {
    const flow = links.get(JSON.stringify([row.client, row.ID]))
    const d = dayKey(row.FirstSeen)
    const project = catalog.get(flow?.ProjectID)
    const key = {
      Project: project
        ? project.Name + ' · ' + project.ID
        : 'No retained project',
      Day: d,
      Month: d.slice(0, 7),
      Harness: row.Tool,
      Client: row.client,
      Profile: [row.client, row.Tool, row.Profile].join(' / '),
      Model: row.Tool + ' / ' + (row.Model || 'Default or unknown'),
      Workspace: row.client + ' / ' + (row.WorkDir || 'Launch directory'),
      Workflow: flow ? flow.Name + ' · ' + flow.ID : 'No retained workflow',
    }[dimension]
    if (!groups.has(key))
      groups.set(key, {
        label: key,
        ...(dimension === 'Project' && project?.BudgetUSD
          ? { budget: project.BudgetUSD }
          : {}),
        sessions: 0,
        measured: 0,
        priced: 0,
        values: {},
      })
    const group = groups.get(key)
    group.sessions++
    let used = false,
      priced = false
    for (const k of [
      'Input',
      'Output',
      'Cached',
      'CacheWrite',
      'USD',
      'EstimatedUSD',
    ]) {
      const n = usageValue(row.Usage, k)
      if (n === undefined) continue
      used = true
      if (k === 'USD' || k === 'EstimatedUSD') priced = true
      group.values[k] = (group.values[k] ?? 0) + n
    }
    if (used) group.measured++
    if (priced) group.priced++
  }
  return [...groups.values()].sort((a, b) =>
    dimension === 'Day' || dimension === 'Month'
      ? b.label.localeCompare(a.label)
      : b.sessions - a.sessions || a.label.localeCompare(b.label),
  )
}
