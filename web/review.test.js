import test from 'node:test'
import assert from 'node:assert/strict'
import { patchRows, gitChanges, reviewItems, matchPath } from './review.js'
import { prepareFile, checkBatch } from './attachments.js'
test('unified and split patches preserve line offsets and headers', () => {
  const text =
    'diff --git a/main b/main\n--- a/main\n+++ b/main\n@@ -9,2 +12,3 @@\n one\n-old\n+new\n+more\n'
  const [change] = gitChanges(text)
  assert.equal(change.path, 'main')
  assert.equal(patchRows(text).at(-1)[0].next, 14)
  const pair = patchRows(text, true).at(-2)
  assert.equal(pair[0].old, 10)
  assert.equal(pair[1].next, 13)
  assert.equal(patchRows(text, true).at(-1)[0], undefined)
  assert.deepEqual(gitChanges(''), [])
})
test('review keeps proposed changes and plan steps separate from assistant artifacts', () => {
  const items = reviewItems(
    [
      { label: 'Edit request · src/a', detail: true, text: '-x\n+y' },
      {
        label: 'Plan',
        detail: true,
        text: '[{"step":"Verify","status":"pending"}]',
      },
      { label: 'Codex', turn: 2, text: 'Here\n```json\n{}\n```' },
    ],
    'Codex',
  )
  assert.equal(items.changes[0].source, 'Proposed')
  assert.equal(items.plan[0].step, 'Verify')
  assert.equal(items.artifacts[0].turn, 2)
  assert.ok(matchPath('srca', 'src/main.go'))
})
test('documents are independent of prompt size and binary formats fail closed', async () => {
  const file = await prepareFile(
    new File(['x'.repeat(5000)], 'main.go'),
    'Codex',
  )
  assert.equal(atob(file.Data).length, 5000)
  assert.throws(() => checkBatch(Array(9).fill(file)))
  await assert.rejects(
    prepareFile(new File(['%PDF-1.4'], 'notes.pdf'), 'Codex'),
  )
  await assert.rejects(prepareFile(new File(['\x00'], 'blob'), 'Claude Code'))
})

test('ZIP selection restricts paths, entry counts and expanded bytes', async () => {
  const { unpack } = await import('./unpack.js')
  const { zipSync, strToU8 } = await import('fflate')
  const bytes = strToU8('hello')
  const [file] = unpack(zipSync({ 'src/main.js': bytes }))
  assert.equal(file.name, 'src · main.js')
  assert.equal(await file.text(), 'hello')
  for (const name of [
    '../private',
    'src/.env',
    '/root',
    'a.pem',
    'folder/nested.zip',
  ])
    assert.throws(() => unpack(zipSync({ [name]: bytes })))
  assert.throws(() =>
    unpack(zipSync({ 'over.txt': new Uint8Array(1024 * 1024) })),
  )
})
import { hunkRange } from './review.js'
import { createPatch } from 'diff'
test('restore coordinates match generated patches with omitted counts and empty files', () => {
  const hunks = (a, b) =>
    createPatch('file', a, b).split('\n').map(hunkRange).filter(Boolean)
  assert.deepEqual(hunks('', 'new\n'), [[0, 0, 1, 1]])
  assert.deepEqual(hunks('first\n', ''), [[1, 1, 0, 0]])
  assert.deepEqual(hunkRange('@@ -9 +12 @@'), [9, 1, 12, 1])
})
