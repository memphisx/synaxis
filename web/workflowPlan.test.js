import test from 'node:test'
import assert from 'node:assert/strict'
import { decodePlan, encodePlan } from './workflowPlan.js'
test('workflow plans preserve dependencies and reject invalid edges', () => {
  const tasks = [1, 1, 2].map((Number) => ({
    To: 'lab',
    Description: 'Check',
    Number,
  }))
  tasks[2].Needs = [1]
  const decoded = decodePlan(encodePlan('Demo', tasks))
  assert.deepEqual(decoded.stages[2].Needs, [1])
  for (const needs of [[2, 2], [0], [3], [-1], [4], ['1']]) {
    tasks[2].Needs = needs
    assert.throws(() => decodePlan(encodePlan('Demo', tasks)))
  }
})
test('commit conditions only apply to later stages', () => {
  const tasks = [1, 2].map((Number) => ({
    Number,
    To: 'lab',
    Description: 'Build',
  }))
  tasks[1].RequireCommit = true
  assert.equal(
    decodePlan(encodePlan('Demo', tasks)).stages[1].RequireCommit,
    true,
  )
  tasks[0].RequireCommit = true
  assert.throws(() => decodePlan(encodePlan('Demo', tasks)))
})
