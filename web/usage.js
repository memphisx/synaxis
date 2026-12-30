// Cache fields may overlap input counts. Keep provider measurements separate.
export function usageSummary(rows) {
  const totals = {}
  let runs = 0,
    priced = 0
  for (const { Usage } of rows) {
    if (!Usage) continue
    let measured = false
    for (const key of ['Input', 'Output', 'Cached', 'CacheWrite', 'USD']) {
      const n = Usage[key]
      if (!Number.isFinite(n) || n < 0) continue
      totals[key] = (totals[key] ?? 0) + n
      measured = true
      if (key === 'USD') priced++
    }
    if (measured) runs++
  }
  const parts = []
  for (const [key, label] of Object.entries({
    Input: 'input',
    Output: 'output',
    Cached: 'cache read',
    CacheWrite: 'cache write',
  })) {
    if (key in totals)
      parts.push(totals[key].toLocaleString() + ' ' + label + ' tokens')
  }
  if (priced) parts.push('$' + totals.USD.toFixed(4) + ' USD')
  return { runs, priced, text: parts.join(' · ') }
}
