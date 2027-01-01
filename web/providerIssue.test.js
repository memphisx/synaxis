import test from 'node:test'
import assert from 'node:assert/strict'
import { sessionDiagnostic } from './providerIssue.js'

test('session diagnostics expose safe categories and status codes only', () => {
  assert.equal(
    sessionDiagnostic({ Stage: 'turn', Reason: 'dns', HTTP: 502 }),
    'Provider turn · Could not resolve the provider hostname · HTTP 502',
  )
  assert.equal(
    sessionDiagnostic({ Stage: 'turn', Reason: 'private', HTTP: 777 }),
    'Provider turn',
  )
  assert.equal(sessionDiagnostic({ Stage: 'private' }), '')
  assert.equal(sessionDiagnostic(), '')
})
