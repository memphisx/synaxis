import test from 'node:test'
import assert from 'node:assert/strict'
import {
  connectionOrigin,
  readConnections,
  phoneOrigin,
} from './connections.js'

test('save only web origins and normalize addresses', () => {
  assert.equal(
    connectionOrigin(' HTTPS://Example.Invalid:443/ '),
    'https://example.invalid',
  )
  assert.equal(connectionOrigin('http://[::1]:8080'), 'http://[::1]:8080')
  for (const value of [
    '//host',
    'http://user:key@host',
    'https://host/path',
    'https://host/?key=a',
    'https://host#x',
    'file:///tmp',
    'data:,text',
    'https://host\\other',
    'https://host:99999',
    'https://host\n.invalid',
    {},
    null,
  ]) {
    assert.equal(connectionOrigin(value), '')
  }
})
test('revalidate stored destinations before displaying links', () => {
  assert.deepEqual(readConnections('bad'), [])
  assert.deepEqual(
    readConnections(
      JSON.stringify([
        'https://a',
        'https://a/',
        'http://name:pwd@other',
        'https://b',
      ]),
    ),
    ['https://a', 'https://b'],
  )
  assert.equal(
    readConnections(
      JSON.stringify(Array.from({ length: 18 }, (_, i) => 'http://node' + i)),
    ).length,
    12,
  )
})

test('phone codes exclude loopback, wildcard and credential-bearing addresses', () => {
  for (const host of [
    'localhost.',
    'app.localhost',
    '127.0.0.1',
    '127.1',
    '[::1]',
    '[::]',
    '[::ffff:127.0.0.1]',
    '0.0.0.0',
    'user:secret@server',
    'server/?token=x',
  ])
    assert.equal(phoneOrigin('http://' + host), '')
  assert.equal(phoneOrigin('https://Example.local/'), 'https://example.local')
})
