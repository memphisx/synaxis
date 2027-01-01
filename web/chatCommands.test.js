import test from 'node:test'
import assert from 'node:assert/strict'
import { chatCommands, chatAction } from './chatCommands.js'
import { runEvents } from './runEvents.js'
test('Claude commands follow the connected session, including plugin commands', () => {
  const job = {
    Tool: 'Claude Code',
    OneShot: {},
    ChatState: { Commands: ['project:check', 'context'] },
  }
  assert.ok(chatCommands(job).includes('project:check'))
  assert.deepEqual(chatAction(job, '/project:check hello'), {})
  assert.ok(chatAction(job, '/rc').error)
  job.ChatState.Commands.push('rc')
  assert.deepEqual(chatAction(job, '/rc'), {})
  assert.deepEqual(chatAction(job, '/model'), { choose: true })
  assert.deepEqual(chatAction(job, '/model opus'), { model: 'opus' })
  assert.deepEqual(chatAction(job, '/model default'), { model: '' })
  assert.ok(chatAction(job, '/model --invalid').error)
  assert.ok(chatAction(job, '/context', true).error)
  assert.deepEqual(chatAction(job, '/path/to/file'), {})
  assert.equal(
    runEvents(
      '{"type":"system","subtype":"local_command_output","content":"done"}\n',
      job.Tool,
    )[0].text,
    'done',
  )
})
test('Codex commands require native support and Hermes receives its own model command', () => {
  const c = { Tool: 'Codex', OneShot: {} }
  assert.ok(chatAction(c, '/review').error)
  c.OneShot.Native = true
  assert.deepEqual(chatAction(c, '/review changes'), {})
  assert.ok(chatAction(c, '/rename').error)
  const h = {
    Tool: 'Hermes',
    OneShot: { ACP: true },
    ChatState: { Commands: ['model'] },
  }
  assert.deepEqual(chatAction(h, '/model beta'), {})
  assert.deepEqual(chatAction(h, '/skill'), {})
})
