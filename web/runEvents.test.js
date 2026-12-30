import test from 'node:test'
import assert from 'node:assert/strict'
import { runEvents } from './runEvents.js'
const raw = (events) =>
  Buffer.from(
    events.map((e) => JSON.stringify(e)).join('\r\n') + '\r\n',
  ).toString('latin1')
test('Codex completed events preserve Unicode, omit reasoning and show reported usage', () => {
  const stream = raw([
    { type: 'item.completed', item: { type: 'reasoning', text: 'private' } },
    {
      type: 'item.completed',
      item: { type: 'agent_message', text: 'Hello 🌊' },
    },
    { type: 'turn.completed', usage: { input_tokens: 15, output_tokens: 5 } },
  ])
  const rows = runEvents(stream + '{"partial":', 'Codex')
  assert.deepEqual(
    rows.map((r) => r.text),
    ['Hello 🌊', '15 input tokens · 5 output tokens'],
  )
})
test('Claude messages include collapsible tools and deduplicate the final result', () => {
  const events = [
    {
      type: 'assistant',
      message: {
        content: [
          { type: 'tool_use', name: 'Read', input: { file: 'one' } },
          { type: 'text', text: 'Answer' },
        ],
      },
    },
    { type: 'result', result: 'Answer', total_cost_usd: 0.03 },
  ]
  const rows = runEvents(raw(events), 'Claude Code')
  assert.equal(rows[0].detail, true)
  assert.deepEqual(
    rows.map((r) => r.label),
    ['Tool · Read', 'Claude Code', 'Reported usage'],
  )
})
