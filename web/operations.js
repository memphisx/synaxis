import { usageSummary } from './usage.js'

const guidance = {
  pending: 'Awaiting approval',
  ready: 'Ready to configure',
  dispatched: 'Waiting for client confirmation',
  claimed: 'Claimed by client',
  review: 'Awaiting result review',
  failed: 'Inspect failed run before retrying',
  interrupted: 'Check client and session before retrying',
  rejected: 'Rejected',
  cancelled: 'Cancelled',
  skipped: 'Skipped',
  completed: 'Completed',
  running: 'Running',
}

export function operations(flow, rows, now) {
  const stages = new Map()
  const events = []
  const records = []
  let linked = 0
  for (const task of flow.tasks) {
    const number = task.Workflow.Number
    if (!stages.has(number)) stages.set(number, [])
    function metrics(run) {
      if (!run.SessionID) return {}
      const row = rows.find(
        (r) => r.client === task.To && r.ID === run.SessionID,
      )
      linked++
      if (!row) return {}
      records.push(row)
      const end = row?.Ended
        ? Date.parse(row.Ended)
        : row?.status === 'running' && run.Status === 'running'
          ? now
          : NaN
      const seconds = Math.floor((end - Date.parse(row?.FirstSeen)) / 1000)
      const duration =
        seconds >= 0
          ? Math.floor(seconds / 60) + 'm ' + (seconds % 60) + 's'
          : ''
      return { row, duration, usage: usageSummary([row]).text }
    }
    const current = metrics(task)
    const { row } = current
    let state = guidance[task.Status] || task.Status
    if (task.Status === 'blocked') {
      const blockers = flow.tasks.filter(
        (t) => t.Workflow.Number < number && t.Status !== 'completed',
      )
      const first = Math.min(...blockers.map((t) => t.Workflow.Number))
      state = blockers.length
        ? 'Waiting for stage ' +
          first +
          ' · ' +
          blockers
            .filter((t) => t.Workflow.Number === first)
            .map((t) => t.To)
            .join(', ')
        : 'Blocked'
    } else if (flow.Paused && ['ready', 'pending'].includes(task.Status)) {
      state = 'Paused · resume workflow'
    } else if (task.Status === 'running' && row?.status === 'unconfirmed') {
      state = 'Client offline · run unconfirmed'
    }
    stages.get(number).push({
      task,
      state,
      ...current,
      previous: (task.Previous || []).map((run) => ({
        ...run,
        ...metrics(run),
      })),
    })
    for (const run of task.Previous || [])
      events.push({
        Action: 'reopen',
        At: run.Reopened,
        number,
        client: task.To,
        id: task.ID,
      })
    for (const d of task.Decisions || [])
      events.push({ ...d, number, client: task.To, id: task.ID })
  }
  return {
    stages: [...stages].sort(([a], [b]) => a - b),
    events: events.sort((a, b) => Date.parse(b.At) - Date.parse(a.At)),
    linked,
    usage: usageSummary(records),
  }
}
