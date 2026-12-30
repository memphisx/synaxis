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
