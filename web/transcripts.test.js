import test from 'node:test'
import assert from 'node:assert/strict'
import { snapshots, saveSnapshot, readSnapshot } from './transcripts.js'
test('snapshot confidentiality, expiry, deletion and authenticated metadata', async () => {
  const data = new Map()
  const store = {
    get length() {
      return data.size
    },
    key: (i) => [...data.keys()][i],
    getItem: (k) => data.get(k),
    setItem: (k, v) => data.set(k, v),
    removeItem: (k) => data.delete(k),
  }
  const text = 'sample output 🛠'
  const pass = 'test only snapshot phrase'
  await assert.rejects(saveSnapshot(store, text, 'short', 1))
  await assert.rejects(saveSnapshot(store, text, pass, 90))
  const id = await saveSnapshot(store, text, pass, 1)
  assert.ok(!data.get(id).includes(text))
  assert.equal(await readSnapshot(store, id, pass), text)
  await assert.rejects(readSnapshot(store, id, pass + 'x'))
  const other = await saveSnapshot(store, text, pass, 7)
  data.set(other, data.get(id))
  await assert.rejects(readSnapshot(store, other, pass))
  store.removeItem(other)
  await assert.rejects(readSnapshot(store, other, pass))
  data.set('other', 'preserve')
  assert.deepEqual(snapshots(store, Date.now() + 86400000), [])
  assert.equal(data.size, 1)
})
