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
  assert.deepEqual(inboxItems([], { lab }, false), [])
  lab.Activity.s.QuietSince = '2026-01-02'
  assert.notEqual(first.key, inboxItems([], { lab }, true)[0].key)
  lab.Online = false
  assert.deepEqual(inboxItems([], { lab }, true), [])
})
