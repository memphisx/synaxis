import test from 'node:test'
import assert from 'node:assert/strict'
import { batchPlan, batchResult, eligible } from './updates.js'
import { inboxItems } from './inbox.js'
test('only available managed services enter a rolling update', () => {
  const a = {
    Online: true,
    Update: {
      Policy: 'managed',
      Available: 'v1.1.0',
      Target: 'new',
      History: [{ At: 'previous', Result: 'successful' }],
    },
  }
  const list = {
    a,
    manual: { ...a, Update: { ...a.Update, Policy: 'manual' } },
    dev: { ...a, Update: { ...a.Update, Development: true } },
    offline: { ...a, Online: false },
  }
  const plans = batchPlan(list)
  assert.equal(plans.length, 1)
  assert.equal(
    eligible({ ...a, Update: { ...a.Update, Pending: true } }),
    false,
  )
  assert.equal(batchResult(plans[0], a), 'waiting')
  a.Update.History = [{ At: 'current', Result: 'successful' }]
  assert.equal(batchResult(plans[0], a), 'failed')
  a.ClientBuild = 'new'
  assert.equal(batchResult(plans[0], a), 'done')
  a.Update.History[0].Result = 'rolled back'
  assert.equal(batchResult(plans[0], a), 'failed')
  assert.equal(inboxItems([], { a }, true)[0].kind, 'Update')
})
