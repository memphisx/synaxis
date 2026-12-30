import test from 'node:test'
import assert from 'node:assert/strict'
import { usageSummary } from './usage.js'

test('counts only measured sessions and separates missing prices from zero', () => {
  assert.deepEqual(usageSummary([{}, { Usage: { USD: null } }]), {
    runs: 0,
    priced: 0,
    text: '',
  })
  const summary = usageSummary([
    { Usage: { Input: 12, Cached: 4 } },
    { Usage: { Input: 3, Output: 5, USD: 0 } },
    { Usage: { USD: 0.125 } },
    {},
  ])
  assert.deepEqual(summary, {
    runs: 3,
    priced: 2,
    text: '15 input tokens · 5 output tokens · 4 cache read tokens · $0.1250 USD',
  })
})
