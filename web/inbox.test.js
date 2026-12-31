import test from 'node:test'
import assert from 'node:assert/strict'
import { inboxItems } from './inbox.js'

test('inbox includes operator decisions and results but excludes answered questions', () => {
  const tasks = [
    'question',
    'pending',
    'review',
    'ready',
    'completed',
    'failed',
    'interrupted',
  ].map((Status, i) => ({
    ID: String(i),
    Status,
    Updated: new Date(i * 1000).toISOString(),
    To: 'lab',
  }))
  tasks.push({ ID: 'reply', Status: 'completed', To: '' })
  const items = inboxItems(tasks, {}, true)
  assert.deepEqual(
    items.map((i) => i.kind),
    ['Failure', 'Failure', 'Result', 'Review', 'Approval', 'Question'],
  )
  const changed = { ...tasks[0], Updated: '2026-01-01' }
  assert.notEqual(inboxItems([changed], {}, true)[0].key, items.at(-1).key)
})
test('quiet alerts are specific to an online session and quiet interval', () => {
  const lab = {
    Name: 'lab',
    Online: true,
    Activity: { s: { Attention: true, QuietSince: '2026-01-01' } },
    Sessions: [{ ID: 's', Status: 'running' }],
  }
  const [first] = inboxItems([], { lab }, true)
  assert.equal(first.kind, 'Quiet')
  assert.equal(first.possibleInput, false)
  lab.Activity.s.PossibleInput = true
  assert.equal(inboxItems([], { lab }, true)[0].possibleInput, true)
  assert.deepEqual(inboxItems([], { lab }, false), [])
  lab.Activity.s.QuietSince = '2026-01-02'
  assert.notEqual(first.key, inboxItems([], { lab }, true)[0].key)
  lab.Online = false
  assert.deepEqual(inboxItems([], { lab }, true), [])
})

test('claimed task notes surface progress until an operator replies', () => {
  const task = {
    ID: '1',
    Status: 'claimed',
    Messages: [{ From: 'lab', Text: 'Review ready' }],
  }
  assert.equal(inboxItems([task], {}, true)[0].kind, 'Progress')
  task.Messages.push({ From: '', Text: 'Thanks' })
  assert.equal(inboxItems([task], {}, true).length, 0)
  task.Status = 'completed'
  task.To = 'lab'
  assert.equal(inboxItems([task], {}, true)[0].kind, 'Result')
})
test('provider alerts link to the failed profile with stable read state and no raw errors', () => {
  const session = {
    ID: '1',
    Tool: 'Claude Code',
    Profile: 'demo',
    ProviderIssue: 'auth',
    ProviderIssueAt: '2026-12-01T12:00:00Z',
    Status: 'exited',
  }
  const nodes = { desk: { Name: 'desk', Online: true, Sessions: [session] } }
  const [alert] = inboxItems([], nodes, true)
  assert.equal(alert.kind, 'Sign-in')
  assert.equal(alert.session.Profile, 'demo')
  assert.equal(alert.key, inboxItems([], nodes, true)[0].key)
  assert.deepEqual(inboxItems([], nodes, false), [])
  session.ProviderIssueAt = null
  assert.deepEqual(inboxItems([], nodes, true), [])
  session.ProviderIssueAt = '2026-12-02T12:00:00Z'
  session.ProviderIssue = 'unknown'
  assert.deepEqual(inboxItems([], nodes, true), [])
})

test('one sign-in warning per profile, cleared after confirmation', () => {
  const node = {
    Name: 'desk',
    Online: true,
    SignIns: [
      {
        Tool: 'Codex',
        Profile: 'local',
        Since: '2026-12-04T12:00:00Z',
        State: 'unconfirmed',
      },
    ],
  }
  const items = () => inboxItems([], { desk: node }, true)
  assert.equal(items()[0].profile.Profile, 'local')
  node.Sessions = [
    {
      ID: 'one',
      Tool: 'Codex',
      Profile: 'local',
      ProviderIssue: 'auth',
      ProviderIssueAt: '2026-12-04T12:10:00Z',
    },
  ]
  assert.equal(items().length, 1)
  node.Sessions = []
  node.SignIns[0].State = 'confirmed'
  assert.equal(items().length, 0)
})
