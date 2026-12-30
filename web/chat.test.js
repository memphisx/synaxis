import test from 'node:test'
import assert from 'node:assert/strict'
import { chatMessages } from './chat.js'

test('interleaves prompts and appended output without repeating earlier lines', () => {
  const turns = [
    { before: 'Ready', text: 'Check' },
    { before: 'Ready\nPassed', text: 'Next' },
  ]
  assert.deepEqual(chatMessages(turns, 'Ready\nPassed\nDone'), [
    { text: 'Ready' },
    { mine: true, text: 'Check' },
    { text: 'Passed' },
    { mine: true, text: 'Next' },
    { text: 'Done' },
  ])
})

test('a redraw keeps the replacement screen and an unchanged screen adds nothing', () => {
  const turns = [{ before: 'Loading', text: 'Explain' }]
  const waiting = [{ text: 'Loading' }, { mine: true, text: 'Explain' }]
  assert.deepEqual(chatMessages(turns, 'Loading'), waiting)
  assert.deepEqual(chatMessages(turns, 'Result'), [...waiting, { text: 'Result' }])
})
