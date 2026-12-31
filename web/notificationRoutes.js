// Dashboard key, label, background destination, previous background preference.
export const routes = [
  ['pressure', 'Host resource warnings', 'clients'],
  ['connections', 'Client connectivity', 'overview'],
  ['exits', 'Session exits', 'history'],
  ['quiet', 'Quiet alerts', 'inbox', 'quiet'],
  ['tasks', 'Questions and reviews', 'inbox', 'tasks'],
  ['permissions', 'Tool permission requests', 'approvals', 'tasks'],
  ['budgets', 'Project budget warnings', 'projects', 'budgets'],
]

export function notificationDefaults(saved) {
  const defaults = {}
  for (const [key, , , legacy] of routes) {
    defaults[key] = key !== 'budgets'
    defaults[key + 'Background'] = legacy
      ? typeof saved?.[legacy] === 'boolean'
        ? saved[legacy]
        : legacy !== 'budgets'
      : false
  }
  return defaults
}

export function backgroundDestination(settings, key) {
  if (!settings.background || !settings[key + 'Background']) return
  return routes.find(([name]) => name === key)?.[2]
}

export function tracksBudget(settings) {
  return settings.budgets || !!backgroundDestination(settings, 'budgets')
}
