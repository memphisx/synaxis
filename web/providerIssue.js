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
    'Connection interrupted. Check the last action in the session before retrying to avoid running it twice.',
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
