const hints = new Map([
  [
    'auth',
    'Sign-in problem. Check the selected profile on the client before retrying.',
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
