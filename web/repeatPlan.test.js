import test from 'node:test'
import assert from 'node:assert/strict'
import { repeatPlan } from './repeatPlan.js'

test('repeat waits for every branch and remaps custom dependencies', () => {
  const plan = repeatPlan([
    { parallel: true },
    { parallel: true },
    { parallel: false, Needs: [2], RequireCommit: true },
  ])
  assert.equal(plan[3].parallel, false)
  assert.equal(plan[4].parallel, true)
  assert.deepEqual(plan[3].Needs, [1, 2, 3])
  assert.deepEqual(plan[4].Needs, [1, 2, 3])
  assert.deepEqual(plan[5].Needs, [5])
  assert.equal(plan[5].RequireCommit, true)
  plan[5].Needs.push(4)
  assert.deepEqual(plan[2].Needs, [2])
  assert.equal(repeatPlan(plan).length, 12)
  assert.throws(() => repeatPlan([...plan, {}]))
})
