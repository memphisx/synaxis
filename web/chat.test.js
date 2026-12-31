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

import { codexScreen, codexResumePicker } from './chat.js'
test('interactive Codex prose wraps to the reader without reformatting diffs or code', () => {
  const output =
    '› Previous prompt\n• I checked the\n  package and found\n  a follow-\n  up.\n\n  - old\n  + new\n\n• Code:\n```\n  retain\n  indentation\n```'
  const result = codexScreen(output)
  assert.equal(result[0].detail, true)
  assert.equal(
    result[1].text,
    'I checked the package and found a follow-up.\n\n  - old\n  + new',
  )
  assert.equal(result[2].text, 'Code:\n```\n  retain\n  indentation\n```')
  assert.deepEqual(codexScreen('a\n  b'), [{ text: 'a\n  b' }])
})

test('Codex resume controls stay out of chat only while active', () => {
  const footer =
    '\n'.repeat(24) +
    '──── 0 / 0 · 100% ─\n enter resume  esc start new  ^c quit  tab focus sort/filter  ←/→ change option\n^o comfortable view  ^t transcript  ^e expand  ↑/↓ browse'
  assert.equal(codexResumePicker(footer), true)
  assert.deepEqual(codexScreen(footer), [])
  assert.equal(codexResumePicker(footer + '\n• Ready'), false)
  assert.equal(
    codexResumePicker('Explain enter resume esc start new ^c quit'),
    false,
  )
  assert.deepEqual(codexScreen('\n  \n  code'), [{ text: '  code' }])
})
