const hints = new Map([
  [
    'budget',
    'The run reached its turn or spending limit. Review completed work before continuing.',
  ],
  ['overloaded', 'The provider is busy. Wait before trying again.'],
  [
    'model',
    'Model unavailable. Check sign-in under Profiles and choose a model available to that account.',
  ],
  [
    'network',
    'The provider connection failed. Check the client log and the last session action before retrying.',
  ],
  [
    'auth',
    'Sign-in problem. Open Profiles to check the selected account or sign in again.',
  ],
  [
    'rate',
    'Rate limit. Wait for the provider’s retry window before launching more work.',
  ],
  [
    'quota',
    'Quota or billing limit. Review the provider account before retrying.',
  ],
  [
    'context',
    'Context limit. Save a handover and start a shorter conversation.',
  ],
  [
    'repeated',
    'Repeated errors. Inspect the latest provider messages before retrying.',
  ],
])
export function providerIssue(code) {
  return hints.get(code) || ''
}

const stages = new Map(
  Object.entries({
    validation: 'Session validation',
    limits: 'Resource limits',
    workspace: 'Workspace selection',
    profile: 'Profile setup',
    options: 'Launch options',
    process: 'Harness process',
    initialize: 'Provider initialization',
    thread: 'Conversation setup',
    'turn-start': 'Starting the turn',
    turn: 'Provider turn',
    provider: 'Provider request',
    adapter: 'Session adapter',
  }),
)
const reasons = new Map(
  Object.entries({
    dns: 'Could not resolve the provider hostname',
    tls: 'Secure connection or certificate verification failed',
    refused: 'Connection refused',
    timeout: 'Request timed out',
    stream: 'Response stream disconnected',
    missing: 'Required file, directory or executable missing',
    denied: 'Permission denied',
    unavailable: 'Required resource unavailable',
    'not-repo': 'Select a trusted Git workspace',
    keychain: 'Claude could not access the keychain',
  }),
)
export function sessionDiagnostic(d) {
  if (!stages.has(d?.Stage)) return ''
  return [
    stages.get(d.Stage),
    reasons.get(d.Reason),
    Number.isInteger(d.HTTP) && d.HTTP >= 400 && d.HTTP <= 599
      ? 'HTTP ' + d.HTTP
      : '',
  ]
    .filter(Boolean)
    .join(' · ')
}
