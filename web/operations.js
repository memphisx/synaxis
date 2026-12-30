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
        (t) =>
          (task.Workflow.Needs?.length
            ? task.Workflow.Needs.includes(t.Workflow.Index)
            : t.Workflow.Number === number - 1) && t.Status !== 'completed',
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

export function diagnosis(status, outcome) {
  if (status === 'interrupted')
    return 'The client stopped reporting this session. Check for work still running and inspect the checkout before retrying.'
  if (status !== 'failed') return ''
  switch (outcome) {
    case 'memory threshold exceeded':
      return 'The watchdog stopped this run after repeated memory overruns. Reduce the workload or review the memory limit.'
    case 'CPU threshold exceeded':
      return 'The watchdog stopped this run after sustained CPU usage above its limit. Review concurrency and the CPU limit.'
    case 'resource sampling unavailable':
      return 'Resource monitoring failed. Check client sampling before restarting limited work.'
    case 'incomplete':
      return 'The harness ended without confirming completion. Check its final output and any local changes.'
    case 'failed':
      return 'Check the harness installation, selected profile and checkout. Inspect the session for launch errors.'
    default:
      return /^exit status \d+$/.test(outcome)
        ? 'The process returned ' +
            outcome +
            '. Review the last command and its output before retrying.'
        : 'Inspect the session and working tree before retrying. No specific cause was recorded.'
  }
}

// Build a portable report only from published outcomes and controlled labels.
export function workflowSummary(flow, report) {
  const count = (states) =>
    flow.tasks.filter((t) => states.includes(t.Status)).length
  const done = count(['completed'])
  const failed = count(['failed', 'interrupted'])
  const closed = count(['cancelled', 'rejected', 'skipped'])
  const awaiting = count(['pending', 'review'])
  const active = count(['running', 'dispatched', 'claimed'])
  const state =
    done === flow.tasks.length
      ? 'Complete'
      : done + closed === flow.tasks.length
        ? 'Closed'
        : flow.Paused
          ? 'Paused'
          : failed
            ? 'Needs attention'
            : 'In progress'
  const headline = [
    state,
    done + ' of ' + flow.tasks.length + ' completed',
    active && active + ' active',
    awaiting && awaiting + ' awaiting review',
    failed && failed + ' failed or interrupted',
    closed && closed + ' closed without completion',
  ]
    .filter(Boolean)
    .join(' · ')
  const lines = [flow.Name, headline]
  if (report.linked)
    lines.push(
      'Priced runs ' + report.usage.priced + ' / ' + report.linked,
      report.usage.text,
    )
  for (const [number, runs] of report.stages) {
    lines.push('', 'Stage ' + number)
    for (const { task, state, duration, row, previous } of runs) {
      lines.push([task.To, state, duration].filter(Boolean).join(' · '))
      if (previous.length)
        lines.push(
          'Previous attempts ' + (previous.length + (task.OlderAttempts || 0)),
        )
      const issue = diagnosis(task.Status, row?.status)
      if (issue) lines.push(issue)
      if (task.Status === 'completed' && task.Result) lines.push(task.Result)
      if (task.Handoff) lines.push('Commit ' + task.Handoff.Head)
    }
  }
  return { headline, text: lines.join('\n') }
}
