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
      if (!node.Online) continue
      for (const session of node.Sessions || []) {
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
