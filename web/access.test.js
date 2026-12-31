import test from 'node:test'
import assert from 'node:assert/strict'
import { accessFailure, accessIssue, apiFetch, checkAccess } from './access.js'

test('distinguishes gateway challenges from rejected credentials, permissions and outages', () => {
  const html = (status) =>
    new Response('<html>', {
      status,
      headers: { 'Content-Type': 'text/html; charset=UTF-8' },
    })
  for (const status of [200, 401, 403])
    assert.equal(accessFailure(html(status), '/tasks'), 'gateway')
  assert.equal(accessFailure(html(503), '/api'), '')
  const denied = new Response('', { status: 401 })
  assert.equal(accessFailure(denied, '/auth/login'), '')
  assert.equal(accessFailure(denied, '/auth/setup'), '')
  assert.equal(accessFailure(denied, '/tasks'), 'account')
  assert.equal(accessFailure(new Response('', { status: 403 }), '/tasks'), '')
})
test('stops redirects and never resubmits blocked commands', async (t) => {
  const request = t.mock.method(globalThis, 'fetch', async (_, opts) => {
    assert.equal(opts.redirect, 'manual')
    return { type: 'opaqueredirect', headers: new Headers() }
  })
  await assert.rejects(apiFetch('/api', { method: 'POST', body: 'command' }))
  assert.equal(accessIssue.value, 'gateway')
  await assert.rejects(apiFetch('/tasks'))
  assert.equal(request.mock.callCount(), 1)
  accessIssue.value = ''
})
test('coalesces checks and leaves ordinary connection failures alone', async (t) => {
  const request = t.mock.method(globalThis, 'fetch', async () => {
    throw TypeError('offline')
  })
  assert.deepEqual(await Promise.all([checkAccess(), checkAccess()]), [
    false,
    false,
  ])
  assert.equal(request.mock.callCount(), 1)
  assert.equal(accessIssue.value, '')
  request.mock.mockImplementation(async () => Response.json({ setup: false }))
  assert.equal(await checkAccess(), true)
})
