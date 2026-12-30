// A saved destination is a bare web origin. Always require a fresh sign-in there.
export function connectionOrigin(value) {
  if (typeof value !== 'string') return ''
  const raw = value.trim()
  if (raw.length > 512 || !/^https?:\/\/[^\s@/?#\\]+\/?$/i.test(raw)) return ''
  try {
    const url = new URL(raw)
    if (
      url.username ||
      url.password ||
      url.pathname !== '/' ||
      url.search ||
      url.hash
    )
      return ''
    return url.origin
  } catch {
    return ''
  }
}

export function readConnections(raw) {
  try {
    const entries = JSON.parse(raw)
    if (Array.isArray(entries))
      return [...new Set(entries.map(connectionOrigin).filter(Boolean))].slice(
        0,
        12,
      )
  } catch {}
  return []
}

// A phone's loopback address points back to the phone.
export function phoneOrigin(value) {
  const origin = connectionOrigin(value)
  if (!origin) return ''
  const host = new URL(origin).hostname.replace(/\.$/, '')
  if (
    /(^|\.)localhost$/.test(host) ||
    /^(127\.|0\.0\.0\.0$)/.test(host) ||
    /^\[::(?:1|ffff:7f[\da-f]{2}:[\da-f]+)?\]$/.test(host)
  )
    return ''
  return origin
}
