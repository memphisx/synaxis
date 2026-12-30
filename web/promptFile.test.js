import test from 'node:test'
import assert from 'node:assert/strict'
import { appendFile, promptBytes, readPromptFile } from './promptFile.js'

const file = (text, name = 'notes.md') =>
  Object.assign(new Blob([text]), { name })
test('inserts normalized text without breaking nested code fences', async () => {
  const block = await readPromptFile(file('π\r\n\t```'))
  assert.equal(block, 'File notes.md\n````\nπ\n    ```\n````')
  assert.equal(appendFile('Review', block), 'Review\n\n' + block)
  assert.equal(promptBytes('π'), 2)
})
test('rejects invalid names, large files and binary data', async () => {
  for (const f of [
    file('   '),
    file('a', 'name\nb'),
    file('a', '\u202efile'),
    file('a\0'),
    file(new Uint8Array([255])),
    file('π'.repeat(2050)),
  ])
    await assert.rejects(readPromptFile(f))
})
