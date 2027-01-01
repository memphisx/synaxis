import { providerIssue } from './providerIssue.js'
const kinds = {
  question: 'Question',
  pending: 'Approval',
  review: 'Review',
  failed: 'Failure',
  interrupted: 'Failure',
  completed: 'Result',
}

export function inboxItems(tasks, nodes, connected) {
  const items = []
  for (const task of tasks) {
    const latest = task.Messages?.at(-1)
    const kind =
      task.Status === 'claimed' && latest?.From
        ? 'Progress'
        : kinds[task.Status]
    // Operator replies are already known to their author.
    if (!kind || (kind === 'Result' && !task.To)) continue
    items.push({
      kind,
      key: JSON.stringify([task.ID, task.Status, task.Updated]),
      updated: task.Updated,
      task,
    })
  }
  if (connected)
    for (const node of Object.values(nodes)) {
      const update = node.Update?.History?.[0]
      if (update && ['failed', 'rolled back'].includes(update.Result))
        items.push({
          kind: 'Update',
          client: node.Name,
          update,
          updated: update.At,
          key: JSON.stringify([node.Name, 'update', update.At]),
        })
      if (!node.Online) continue
      for (const profile of node.SignIns || []) {
        if (!['unconfirmed', 'unavailable', 'expiring'].includes(profile.State))
          continue
        if (
          node.Sessions?.some(
            (s) =>
              s.Tool === profile.Tool &&
              s.Profile === profile.Profile &&
              s.ProviderIssue === 'auth' &&
              s.ProviderIssueAt,
          )
        )
          continue
        items.push({
          kind: 'Sign-in',
          client: node.Name,
          profile,
          updated: profile.Since,
          issue:
            profile.State === 'expiring'
              ? 'Hermes reported a login expiry within the hour or in the past. Check your provider.'
              : profile.State === 'unconfirmed'
                ? 'The CLI could not confirm sign-in. Check the profile before starting work.'
                : 'The client could not run the sign-in check. Check the CLI installation.',
          key: JSON.stringify([
            node.Name,
            profile.Tool,
            profile.Profile,
            profile.State,
            profile.Since,
          ]),
        })
      }
      for (const session of node.Sessions || []) {
        const issue = providerIssue(session.ProviderIssue)
        if (issue && session.ProviderIssueAt) {
          const updated = session.ProviderIssueAt
          items.push({
            kind: session.ProviderIssue === 'auth' ? 'Sign-in' : 'Provider',
            issue,
            updated,
            client: node.Name,
            session,
            key: JSON.stringify([
              node.Name,
              session.ID,
              session.ProviderIssue,
              updated,
            ]),
          })
        }
        const state = node.Activity?.[session.ID]
        if (session.Status !== 'running' || !state?.Attention) continue
        items.push({
          kind: 'Quiet',
          possibleInput: !!state.PossibleInput,
          updated: state.QuietSince,
          client: node.Name,
          session,
          key: JSON.stringify([node.Name, session.ID, state.QuietSince]),
        })
      }
    }
  return items.sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated))
}
