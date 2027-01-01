import { test } from 'node:test'
import assert from 'node:assert/strict'
import { inventory, handoff, launchFor } from './conversationIndex.js'
import { unlockDrafts, draftSlot } from './transcripts.js'
import { reviewItems } from './review.js'
test('search includes earlier answers and labels stay scoped to the client', () => {
  const session = (ID, reply) => ({
    ID,
    Tool: 'Codex',
    Profile: 'default',
    OneShot: { Native: true },
    Output:
      JSON.stringify({
        type: 'item.completed',
        item: { type: 'agent_message', text: reply },
      }) + '\n',
  })
  const nodes = {
    alpha: {
      Sessions: [
        session('a', 'first keyword'),
        { ...session('b', 'last'), Parent: 'a' },
      ],
    },
    beta: { Sessions: [session('b', 'unrelated')] },
  }
  const list = inventory(
    nodes,
    new Map([['["alpha","a"]', { text: 'Prompt title' }]]),
    'keyword',
  )
  assert.equal(list.length, 1)
  assert.equal(list[0].title, 'Prompt title')
  assert.equal(list[0].history.length, 2)
  const launch = launchFor(list[0], 'review')
  assert.equal(launch.Node, 'alpha')
  assert.equal(launch.Parent, undefined)
  assert.equal(launch.OneShot.Native, true)
  assert.throws(() => launchFor(list[0], '/fork'))
  assert.throws(() => launchFor(list[0], '😀'.repeat(1100)))
  assert.equal(
    handoff(
      [
        { mine: true, text: 'hello' },
        { label: 'Codex', text: 'reply' },
        { detail: true, text: 'hidden' },
      ],
      'Codex',
    ).includes('hidden'),
    false,
  )
})
test('draft saves survive reopening, reject stale tabs, and never contain plaintext', async () => {
  const data = new Map()
  const storage = {
    getItem: (k) => data.get(k),
    setItem: (k, v) => data.set(k, v),
  }
  const pass = 'test only draft password'
  const a = await unlockDrafts(storage, pass)
  const row = {
    draft: 'secret draft marker',
    queue: ['pending'],
    keepFiles: true,
    sentFiles: [{ Name: 'history.txt', Data: 'aGVsbG8=' }],
    attachments: [{ Name: 'private.md' }],
  }
  await a.save('id', row)
  assert.equal(data.get(draftSlot).includes('secret draft marker'), false)
  assert.equal(data.get(draftSlot).includes('history.txt'), false)
  await assert.rejects(unlockDrafts(storage, 'incorrect passphrase'))
  const b = await unlockDrafts(storage, pass)
  assert.deepEqual(b.items.get('id'), row)
  await b.save('id', null)
  await assert.rejects(a.save('id', row))
  assert.equal((await unlockDrafts(storage, pass)).items.size, 0)
})
test('artifact previews only recognize inline image and PDF payloads', () => {
  const result = reviewItems(
    [
      {
        label: 'Codex',
        text: '![image](data:image/png;base64,AAAA) ![remote](https://example.invalid/image)',
      },
    ],
    'Codex',
  )
  assert.equal(result.artifacts.length, 1)
  assert.equal(result.artifacts[0].media, 'AAAA')
})
import {
  branchTree,
  turnTotals,
  destinations,
  portablePrompt,
} from './conversationIndex.js'
test('fork and source remain distinct and only known totals count', () => {
  const sessions = [
    { ID: 'a', OneShot: {}, Usage: { Input: 0 } },
    { ID: 'b', Parent: 'a', OneShot: {}, Usage: { Output: 33 } },
    { ID: 'c', BranchedFrom: 'a', OneShot: {} },
  ]
  const rows = inventory({ desk: { Sessions: sessions } })
  assert.deepEqual(
    branchTree(rows).map((h) => [h.s.ID, h.depth]),
    [
      ['a', 0],
      ['b', 0],
      ['c', 1],
    ],
  )
  assert.deepEqual(turnTotals(sessions, [{ id: 'a' }, { id: 'b' }]), {
    Input: { value: 0, coverage: 1 },
    Output: { value: 33, coverage: 1 },
  })
})
test('fresh handoff excludes archived profiles and carries long text without inheriting credentials', () => {
  const node = {
    CanAttach: true,
    Online: true,
    CanRunOnce: true,
    TaskTools: ['Codex'],
    Machine: {
      Profiles: { Codex: ['work', 'old'] },
      Archived: { Codex: ['old'] },
    },
  }
  const rows = destinations({ desk: node })
  assert.equal(rows.length, 1)
  const text = 'hello 📚'.repeat(1200)
  const cmd = portablePrompt(rows[0], node, text)
  assert.equal(Buffer.from(cmd.Attachments[0].Data, 'base64').toString(), text)
  assert.equal(cmd.Profile, 'work')
  assert.throws(() => portablePrompt(rows[0], {}, text))
})
