import { providerIssue } from './providerIssue.js'

// Treat the normalized trigger as a historical observation. Never derive
// actions from the generated recommendation or from operator-supplied notes.
export function reviewAction(task, source) {
  const trigger = task.Trigger || ''
  if (!trigger || task.Status === 'skipped' || task.Status === 'cancelled')
    return null
  const issue = trigger.split('provider diagnostic: ')[1]
  const session = source?.Sessions?.find(
    (s) => s.ID === task.Supervisor.Session,
  )
  const hint = providerIssue(issue)
  if (!source?.Online)
    return {
      message: 'The source is offline. Check connectivity before intervening.',
      page: 'Clients',
    }
  if (!session)
    return {
      message:
        hint ||
        'The original session is no longer live. Check its last recorded result.',
      page: 'History',
    }
  if (
    issue === 'auth' &&
    session.ProviderIssue === 'auth' &&
    session.ProviderIssueAt &&
    session.Profile
  )
    return { message: hint, profile: session }
  if (trigger.includes('tool permission') && session.Permission)
    return {
      message: 'Review the command and its arguments before deciding.',
      page: 'Approvals',
    }
  if (
    trigger.includes('threshold exceeded') ||
    trigger === 'resource sampling unavailable'
  )
    return {
      message:
        'Review recent machine load and limits before starting another run.',
      page: 'Clients',
    }
  if (session.Status === 'running' && trigger.includes('quiet'))
    return {
      message: 'Inspect the terminal for a prompt before sending input.',
      session,
    }
  return {
    message:
      hint ||
      (session.Status === 'running'
        ? 'Check recent output before intervening.'
        : 'Inspect the final output before restarting the work.'),
    session,
  }
}
