import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'

const source = readFileSync(new URL('./worker.js', import.meta.url), 'utf8')
test('notification clicks select only the expected dashboard page', async () => {
  for (const [tag, page] of [
    ['synaxis-approvals', 'approvals'],
    ['synaxis-inbox', 'inbox'],
    ['synaxis-projects', 'projects'],
    ['synaxis-overview', 'overview'],
    ['synaxis-history', 'history'],
    ['unexpected', 'inbox'],
  ]) {
    for (const running of [true, false]) {
      const events = {}
      const calls = []
      const app = {
        url: 'https://example.invalid/#sessions',
        focus: () => calls.push('focus'),
        postMessage: (data) => calls.push(data),
      }
      const self = {
        clients: {
          matchAll: async () => (running ? [app] : []),
          openWindow: (url) => calls.push(url),
        },
        addEventListener: (key, fn) => {
          events[key] = fn
        },
      }
      runInNewContext(source, { self, URL, __VERSION__: 'test', __SHELL__: [] })
      let done
      events.notificationclick({
        notification: { tag, close: () => calls.push('close') },
        waitUntil: (task) => {
          done = task
        },
      })
      await done
      assert.deepEqual(
        calls,
        running ? ['close', 'focus', page] : ['close', '/#' + page],
      )
    }
  }
})

test('closed dashboard pushes only use fixed messages and internal destinations', async () => {
  const events = {}
  let notice
  const self = {
    registration: {
      showNotification: async (title, opts) => {
        notice = { title, ...opts }
      },
    },
    addEventListener: (key, fn) => {
      events[key] = fn
    },
  }
  runInNewContext(source, { self, URL, __VERSION__: 'test', __SHELL__: [] })
  for (const input of [
    'clients',
    'projects',
    'history',
    'private-output',
    'constructor',
  ]) {
    let done
    events.push({
      data: { text: () => input },
      waitUntil: (task) => {
        done = task
      },
    })
    await done
    assert.equal(notice.title, 'Synaxis')
    assert.equal(
      notice.tag,
      'synaxis-' +
        (['clients', 'projects', 'history'].includes(input) ? input : 'inbox'),
    )
    assert.doesNotMatch(notice.body, /private-output|constructor/)
  }
})
