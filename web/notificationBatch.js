import { alertsAllowed } from './quietHours.js'

// Flush once per snapshot, with permission requests first and no timer delay.
const groups = [
  ['permissions', 'Approvals', 'tool permission requests'],
  ['tasks', 'Inbox', 'task updates'],
  ['quiet', 'Inbox', 'sessions need attention'],
  ['exits', 'History', 'sessions ended'],
  ['pressure', 'Clients', 'host resource warnings'],
  ['connections', 'Overview', 'client connectivity changes'],
]

export function notificationBatch(settings, now = new Date()) {
  const events = new Map()
  function add(key, message) {
    const item = events.get(key) ?? { message, count: 0 }
    item.count++
    events.set(key, item)
  }
  function flush(notify, background, navigate) {
    for (const [key, page, plural] of groups) {
      const item = events.get(key)
      if (!item || !alertsAllowed(settings, key === 'permissions', now))
        continue
      // Task background notifications use the broader Inbox change feed.
      if (key !== 'tasks') background(key)
      if (!settings[key]) continue
      notify({
        message: item.count === 1 ? item.message : item.count + ' ' + plural,
        actions: [
          {
            label: key === 'permissions' ? 'Review' : 'Open ' + page,
            handler: () => navigate(page),
          },
        ],
      })
    }
    events.clear()
  }
  return { add, flush }
}
