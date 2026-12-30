import test from 'node:test'
import assert from 'node:assert/strict'
import { chart, recordUsage } from './resources.js'
const node = (seconds) => ({
  Online: true,
  Seen: new Date(seconds * 1000).toISOString(),
})
const job = { CPU: 120, RSS: 2048, Status: 'running' }
test('terminal bursts coalesce and old reports age out', () => {
  let data = recordUsage([], job, node(0))
  data = recordUsage(data, { ...job, CPU: 170 }, node(1))
  assert.deepEqual(data, [{ time: 0, cpu: 170, memory: 2 }])
  for (let i = 2; i <= 162; i++) data = recordUsage(data, job, node(i))
  assert.equal(chart(data, 'cpu').peak, 120)
  assert.equal(data.length, 61)
  assert.equal(data[0].time, 42)
  assert.equal(chart(data, 'cpu').points.at(-1).x, 258)
})
test('offline and ended sessions freeze the graph, missing reports leave gaps', () => {
  const data = recordUsage([], job, node(0))
  assert.equal(recordUsage(data, job, { ...node(4), Online: false }), data)
  assert.equal(recordUsage(data, { ...job, Status: 'exited' }, node(6)), data)
  const graph = chart(recordUsage(data, job, node(8)), 'memory')
  assert.equal(graph.path.match(/M/g).length, 2)
})
