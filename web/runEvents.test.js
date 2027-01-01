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

test('Hermes joins deltas and uses the authoritative result after a replay gap', () => {
  const events = [
    { type: 'tool_use', name: 'read', input: {} },
    { type: 'tool_result', name: 'read', output: 'ok' },
    { type: 'text', text: 'A' },
    { type: 'text', text: ' ' },
    { type: 'text', text: 'reply' },
  ]
  assert.equal(runEvents(raw(events), 'Hermes').at(-1).text, 'A reply')
  events.push({
    type: 'result',
    exit_code: 0,
    text: 'A reply restored',
    tokens: { input: 13 },
  })
  assert.deepEqual(
    runEvents(raw(events), 'Hermes').map((r) => r.text),
    ['{}', 'ok', 'A reply restored', '13 input tokens'],
  )
})

test('Claude streams answer text, replacing provisional text with complete answers', () => {
  const delta = (text, type = 'text_delta') => ({
    type: 'stream_event',
    event: { type: 'content_block_delta', index: 0, delta: { type, text } },
  })
  const events = [
    delta('ignore', 'thinking_delta'),
    delta('Hi'),
    delta(' '),
    delta('🌊'),
  ]
  const messages = () =>
    runEvents(raw(events), 'Claude Code').map((r) => r.text)
  assert.deepEqual(messages(), ['Hi 🌊'])
  events.push({
    type: 'assistant',
    message: { content: [{ type: 'text', text: 'Hi 🌊!' }] },
  })
  assert.deepEqual(messages(), ['Hi 🌊!'])
  events.push({ type: 'result', result: 'Hi 🌊!' })
  assert.deepEqual(messages(), ['Hi 🌊!'])
})
test('Claude result restores an incomplete stream after replay truncation', () => {
  const events = [
    {
      type: 'stream_event',
      event: {
        type: 'content_block_delta',
        index: 3,
        delta: { type: 'text_delta', text: 'tail' },
      },
    },
    { type: 'result', result: 'Complete tail' },
  ]
  assert.deepEqual(
    runEvents(raw(events), 'Claude Code').map((r) => r.text),
    ['Complete tail'],
  )
})
test('Claude edit previews identify proposed changes and preserve multiline text', () => {
  const [edit] = runEvents(
    raw([
      {
        type: 'assistant',
        message: {
          content: [
            {
              type: 'tool_use',
              name: 'Edit',
              input: {
                file_path: 'README.md',
                old_string: 'a\nb',
                new_string: 'c',
                replace_all: true,
              },
            },
          ],
        },
      },
    ]),
    'Claude Code',
  )
  assert.equal(edit.label, 'Edit request · README.md · Replace all')
  assert.equal(edit.text, '-a\n-b\n+c')
  assert.equal(edit.patch, true)
})
test('Codex renders paths separately and uses only provided diffs', () => {
  const rows = runEvents(
    raw([
      {
        type: 'item.completed',
        item: {
          type: 'file_change',
          changes: [
            { path: 'hello', kind: 'add' },
            { path: 'world', diff: '-old\n+new' },
          ],
        },
      },
    ]),
    'Codex',
  )
  assert.deepEqual(
    rows.map((r) => r.text),
    ['add', '-old\n+new'],
  )
  assert.equal(rows[1].patch, true)
})

test('Codex live commands resolve into one expandable result', () => {
  const item = { id: 'run1', type: 'command_execution', command: 'go test' }
  const start = { type: 'item.started', item }
  assert.equal(runEvents(raw([start]), 'Codex')[0].label, 'Running command')
  const end = {
    type: 'item.completed',
    item: { ...item, status: 'completed', aggregated_output: 'ok' },
  }
  assert.deepEqual(runEvents(raw([start, end]), 'Codex'), [
    { label: 'Command · completed', text: 'go test\nok', detail: true },
  ])
})
test('Codex streams one answer and replaces the draft with the final text', () => {
  const draft = [
    { type: 'agent.delta', id: 'a', text: 'Good ' },
    { type: 'agent.delta', id: 'a', text: 'morning' },
  ]
  assert.equal(runEvents(raw(draft), 'Codex')[0].text, 'Good morning')
  const events = [
    ...draft,
    { type: 'provider.summary', text: 'Reviewed tests' },
    {
      type: 'item.completed',
      item: { type: 'agent_message', id: 'a', text: 'Good morning!' },
    },
    { type: 'context.updated', used: 20, limit: 80 },
  ]
  assert.deepEqual(
    runEvents(raw(events), 'Codex').map((r) => r.text),
    ['Reviewed tests', 'Good morning!', '25% context used'],
  )
})
test('Synaxis API combines streamed content and displays usage', () => {
  const stream = raw([
    { type: 'agent.delta', id: 'abc', text: 'Hello ' },
    { type: 'agent.delta', id: 'abc', text: '🌊' },
    { type: 'turn.completed', usage: { input_tokens: 5, output_tokens: 2 } },
  ])
  assert.deepEqual(
    runEvents(stream, 'Synaxis').map((r) => r.text),
    ['Hello 🌊', '5 input tokens · 2 output tokens'],
  )
})

test('live command output resolves into one completion with duration and exit status', () => {
  const start = {
    type: 'item.started',
    item: { type: 'command_execution', id: 'a', command: 'test' },
  }
  const delta = { type: 'command.delta', id: 'a', text: 'checking' }
  assert.equal(
    runEvents(raw([start, delta]), 'Codex')[0].text,
    'test\nchecking',
  )
  const complete = {
    type: 'item.completed',
    item: {
      ...start.item,
      aggregated_output: 'done',
      status: 'completed',
      exit_code: 0,
      duration_ms: 1250,
    },
  }
  const rows = runEvents(raw([start, delta, complete]), 'Codex')
  assert.equal(rows.length, 1)
  assert.match(rows[0].label, /exit 0 · 1.3s/)
  assert.equal(rows[0].text, 'test\ndone')
})
