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
  assert.deepEqual(chatMessages(turns, 'Result'), [
    ...waiting,
    { text: 'Result' },
  ])
})

import { filterChat, chatExport } from './chat.js'
test('chat export respects search and includes tool details only for matched messages', () => {
  const rows = [
    { mine: true, text: 'private' },
    { label: 'Tool result', text: 'File complete' },
  ]
  assert.equal(
    chatExport(filterChat(rows, ' COMPLETE '), 'Hermes'),
    '[Tool result]\nFile complete\n',
  )
  assert.deepEqual(filterChat(rows, 'You'), [rows[0]])
})

import { forkDraft } from './chat.js'
test('fork includes retained prompts and answers only up to the selected reply', () => {
  const rows = [
    { mine: true, text: 'start' },
    { label: 'CLI output', text: 'secret' },
    { label: 'Codex', detail: true, text: 'trace' },
    { label: 'Codex', text: 'reply' },
    { mine: true, text: 'later' },
  ]
  const draft = forkDraft(rows, rows[3], 'Codex')
  assert.match(draft, /start[\s\S]*reply/)
  assert.doesNotMatch(draft, /secret|trace|later/)
  assert.equal(forkDraft(rows, rows[2], 'Codex'), '')
})
