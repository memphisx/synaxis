export function fleetSnapshot(nodes, connected) {
  const clients = Object.values(nodes).map((node) => {
    const online = connected && node.Online
    const live = online
      ? (node.Sessions || []).filter((s) => s.Status === 'running')
      : []
    return {
      name: node.Name,
      online,
      live,
      tools: node.Tools || [],
      usage: online
        ? {
            cpu: live.reduce((total, session) => total + session.CPU, 0),
            memory: Math.round(
              live.reduce((total, session) => total + session.RSS, 0) / 1024,
            ),
          }
        : null,
    }
  })
  const sessions = clients
    .flatMap((client) =>
      client.live.map((session) => ({
        client: client.name,
        session,
        quiet: !!nodes[client.name].Activity?.[session.ID]?.Attention,
      })),
    )
    .sort((a, b) => Number(b.quiet) - Number(a.quiet))
  return {
    clients,
    sessions,
    online: clients.filter((c) => c.online).length,
    quiet: sessions.filter((s) => s.quiet).length,
    memory: Math.round(
      sessions.reduce((sum, s) => sum + s.session.RSS, 0) / 1024,
    ),
  }
}

// Saved summaries are visible before authentication. Persist only aggregate counts.
export function fleetCounts(fleet, savedAt = Date.now()) {
  return {
    savedAt,
    clients: fleet.clients.length,
    online: fleet.online,
    running: fleet.sessions.length,
    quiet: fleet.quiet,
  }
}

export function readFleetCounts(raw) {
  try {
    const { savedAt, clients, online, running, quiet } = JSON.parse(raw)
    if (
      [savedAt, clients, online, running, quiet].every(
        (n) => Number.isSafeInteger(n) && n >= 0,
      ) &&
      savedAt > 0 &&
      Number.isFinite(new Date(savedAt).getTime()) &&
      online <= clients &&
      quiet <= running &&
      (online || !running)
    )
      return { savedAt, clients, online, running, quiet }
  } catch {}
  return null
}
