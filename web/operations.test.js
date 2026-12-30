import test from 'node:test'
import assert from 'node:assert/strict'
import { operations, workflowSummary, diagnosis } from './operations.js'

const first = {
  To: 'Atlas',
  SessionID: 'same',
  Status: 'completed',
  Workflow: { Number: 1 },
  Decisions: [{ Action: 'approve', At: '2026-01-01' }],
}
const other = {
  ...first,
  To: 'Zephyr',
  Status: 'running',
  Decisions: [{ Action: 'approve', At: '2026-01-02' }],
}
const last = { To: 'Atlas', Status: 'blocked', Workflow: { Number: 2 } }
const flow = { tasks: [last, first, other] }
const row = {
  client: 'Atlas',
  ID: 'same',
  FirstSeen: '2026-01-01T00:00:00Z',
  Ended: '2026-01-01T00:01:05Z',
  Usage: { USD: 0.25 },
}

test('parallel stages identify remaining blockers and order decisions', () => {
  const { stages, events, usage, linked } = operations(flow, [row], 0)
  assert.deepEqual(
    stages.map(([n]) => n),
    [1, 2],
  )
  assert.equal(stages[1][1][0].state, 'Waiting for stage 1 · Zephyr')
  assert.deepEqual(
    events.map((e) => e.client),
    ['Zephyr', 'Atlas'],
  )
  assert.equal(stages[0][1][0].duration, '1m 5s')
  assert.equal(stages[0][1][1].row, undefined)
  assert.equal(usage.priced, 1)
  assert.equal(linked, 2)
})
test('offline runs stop counting time and missing prices stay unknown', () => {
  const live = {
    ...row,
    client: 'Zephyr',
    Ended: null,
    status: 'running',
    Usage: { Input: 12 },
  }
  const run = () => operations(flow, [live], Date.parse(row.Ended))
  assert.equal(run().stages[0][1][1].duration, '1m 5s')
  live.status = 'unconfirmed'
  const entry = run().stages[0][1][1]
  assert.equal(entry.duration, '')
  assert.match(entry.state, /offline/)
  assert.equal(run().usage.priced, 0)
})

test('returned runs retain cost and timing with or without a replacement', () => {
  const task = {
    ...first,
    Previous: [
      { SessionID: 'expired', Status: 'interrupted', Reopened: '2026-01-02' },
      { SessionID: 'old', Status: 'failed', Reopened: '2026-01-03' },
    ],
  }
  const rows = [row, { ...row, ID: 'old', status: 'exit status 2' }]
  const report = operations({ tasks: [task] }, rows, 0)
  assert.equal(report.linked, 3)
  assert.equal(report.usage.priced, 2)
  assert.match(report.usage.text, /0.5000 USD/)
  assert.equal(report.events[0].Action, 'reopen')
  const previous = report.stages[0][1][0].previous
  assert.equal(previous[0].row, undefined)
  assert.equal(previous[1].row.status, 'exit status 2')
  task.SessionID = ''
  assert.equal(operations({ tasks: [task] }, rows, 0).usage.priced, 1)
})

test('workflow reports include published outcomes and bounded diagnostics', () => {
  const sample = {
    ...flow,
    Name: 'Build',
    tasks: [
      { ...first, Result: 'Ready', RunDir: '/private' },
      { ...other, Status: 'failed', Result: 'draft', Description: 'secret' },
    ],
  }
  const report = operations(
    sample,
    [{ ...row, client: 'Zephyr', status: 'CPU threshold exceeded' }],
    0,
  )
  const { headline, text } = workflowSummary(sample, report)
  assert.match(headline, /Needs attention/)
  assert.match(text, /Ready/)
  assert.match(text, /watchdog/)
  assert.doesNotMatch(text, /private|secret|draft/)
  assert.match(diagnosis('interrupted'), /still running/)
  assert.match(diagnosis('failed', 'exit status 7'), /status 7/)
  assert.doesNotMatch(diagnosis('failed', 'private message'), /private/)
})

test('operations excludes unrelated branches from dependency guidance', () => {
  const group = {
    tasks: [
      { To: 'Unrelated', Status: 'running', Workflow: { Index: 1, Number: 1 } },
      { To: 'Required', Status: 'running', Workflow: { Index: 2, Number: 1 } },
      {
        To: 'Next',
        Status: 'blocked',
        Workflow: { Index: 3, Number: 2, Needs: [2] },
      },
    ],
  }
  assert.equal(
    operations(group, [], 0).stages[1][1][0].state,
    'Waiting for stage 1 · Required',
  )
})
