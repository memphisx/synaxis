const clock = /^(?:[01]\d|2[0-3]):[0-5]\d$/

export function validSchedule({ quietStart, quietEnd }) {
  return (
    clock.test(quietStart) && clock.test(quietEnd) && quietStart !== quietEnd
  )
}

// Evaluate at delivery time so sleeping tabs and local clock changes need no timers.
export function alertsAllowed(settings, permission = false, now = new Date()) {
  if (
    !settings.quietHours ||
    !validSchedule(settings) ||
    (permission && settings.allowPermissions)
  )
    return true
  const { quietStart: start, quietEnd: end } = settings
  const time = [now.getHours(), now.getMinutes()]
    .map((n) => String(n).padStart(2, '0'))
    .join(':')
  return start < end ? time < start || time >= end : time >= end && time < start
}
