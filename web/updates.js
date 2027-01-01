export function updateLabel(node) {
  const u = node.Update
  if (!node.Online) return 'Offline'
  if (!u) return 'No service updater'
  if (u.Draining) return 'Waiting for idle or reconnect'
  if (u.Pending) return 'Preparing update'
  if (u.Development) return 'Development build'
  if (u.Policy === 'manual') return 'Local updates only'
  if (u.Problem) return u.Problem
  if (u.Available) return u.Available + ' available'
  return u.Latest ? 'Current · ' + u.Latest : 'Checking releases'
}
export function eligible(node) {
  const u = node?.Update
  return !!(
    node?.Online &&
    u &&
    !u.Development &&
    !u.Pending &&
    !u.Draining &&
    ['managed', 'automatic'].includes(u.Policy)
  )
}
export function batchPlan(nodes, selected) {
  return Object.entries(nodes)
    .filter(
      ([name, n]) =>
        (!selected || name === selected) &&
        eligible(n) &&
        n.Update.Available &&
        n.Update.Target,
    )
    .map(([name, n]) => ({
      name,
      tag: n.Update.Available,
      target: n.Update.Target,
      previous: n.Update.History?.[0]?.At,
    }))
}
export function batchResult(plan, node) {
  if (!node?.Online || !node.Update) return 'waiting'
  const u = node.Update
  if (u.Problem) return 'failed'
  if (u.Draining || u.Pending) return 'waiting'
  const last = u.History?.[0]
  if (!last || last.At === plan.previous) return 'waiting'
  return last.Result === 'successful' && node.ClientBuild === plan.target
    ? 'done'
    : 'failed'
}
