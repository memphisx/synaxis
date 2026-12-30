// Bucket by report time so terminal bursts don't accelerate the graph.
export const windowSeconds = 120

export function recordUsage(previous = [], session, node) {
  if (!node.Online || session.Status !== 'running') return previous
  const timestamp = Date.parse(node.Seen)
  if (!Number.isFinite(timestamp)) return previous
  const time = Math.floor(timestamp / 2000) * 2
  const last = previous.at(-1)
  if (last && last.time > time) return previous
  const point = { time, cpu: session.CPU, memory: session.RSS / 1024 }
  if (
    last?.time === time &&
    last.cpu === point.cpu &&
    last.memory === point.memory
  )
    return previous
  return [
    ...previous.filter((p) => p.time >= time - windowSeconds && p.time < time),
    point,
  ]
}

export function chart(samples, key) {
  const end = samples.at(-1)?.time
  const peak = Math.max(0, ...samples.map((p) => p[key]))
  const points = samples.map((p) => ({
    x: 2 + 256 * (1 - (end - p.time) / windowSeconds),
    y: 50 - (46 * p[key]) / Math.max(1, peak),
  }))
  const path = points
    .map(({ x, y }, i) => {
      const gap = !i || samples[i].time - samples[i - 1].time > 4
      return (gap ? 'M' : 'L') + x + ' ' + y
    })
    .join(' ')
  return { path, points, peak }
}
