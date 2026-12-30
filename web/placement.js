// A suggestion from the last dashboard sample. Admission is rechecked at dispatch.
export function placement(nodes, current, tool, profile, now = Date.now()) {
  if (!current || !tool || !profile || tool === 'Shell') return
  const candidates = []
  for (const n of Object.values(nodes)) {
    const c = n.Capacity
    if (
      !n.Online ||
      !c?.Limit ||
      c.Drain ||
      n.CapacityError ||
      (c.Group || '') !== (current.Capacity?.Group || '') ||
      !n.Tools?.includes(tool) ||
      !n.Machine?.Profiles?.[tool]?.includes(profile)
    )
      continue
    const m = c.Maintenance
    if (m && Date.parse(m.Start) <= now && now < Date.parse(m.End)) continue
    const running = (n.Sessions || []).filter((s) => s.Status === 'running')
    const matching = running.filter(
      (s) =>
        s.Tool === tool && s.Profile?.toLowerCase() === profile.toLowerCase(),
    ).length
    const free = Math.min(
      c.Limit - running.length,
      (c.PerProfile || c.Limit) - matching,
    )
    if (free > 0)
      candidates.push({ name: n.Name, free, running: running.length })
  }
  return candidates.sort(
    (a, b) =>
      b.free - a.free || a.running - b.running || a.name.localeCompare(b.name),
  )[0]
}
