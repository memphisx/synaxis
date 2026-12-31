import test from 'node:test'
import assert from 'node:assert/strict'
import { reviewAction } from './reviewAction.js'
test('review suggestions are bound to the source and never act on generated text', () => {
  const s = {
    ID: 'abc',
    Status: 'running',
    Profile: 'work',
    ProviderIssue: 'auth',
    ProviderIssueAt: 'now',
  }
  const node = { Online: true, Sessions: [{ ID: 'other' }, s] }
  const task = {
    Supervisor: { Session: 'abc' },
    Status: 'waiting',
    Result: 'provider diagnostic: auth',
    Trigger: 'quiet with a possible interactive confirmation',
  }
  assert.equal(reviewAction(task, node).session, s)
  task.Trigger = 'provider diagnostic: auth'
  assert.equal(reviewAction(task, node).profile, s)
  s.ProviderIssueAt = null
  assert.equal(reviewAction(task, node).profile, undefined)
  task.Trigger =
    'running with a tool permission request awaiting operator review'
  assert.equal(reviewAction(task, node).session, s)
  s.Permission = {}
  assert.equal(reviewAction(task, node).page, 'Approvals')
  assert.equal(reviewAction(task, { Online: true }).page, 'History')
  assert.equal(reviewAction(task, null).page, 'Clients')
  task.Status = 'cancelled'
  assert.equal(reviewAction(task, node), null)
})
