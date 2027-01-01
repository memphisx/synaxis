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

// Assemble the report from an allowlist. Do not serialize a node or session.
export function diagnosticSnapshot(n, connected) {
  const revision = (v) => (/^[a-f0-9]{7,64}$/i.test(v) ? v.slice(0, 12) : null)
  const h = n.Host || {}
  const numeric = (value) => (Number.isFinite(value) ? value : null)
  const system = n.Machine || {}
  return {
    schema: 1,
    online: !!(connected && n.Online),
    clientBuild: revision(n.ClientBuild),
    serverBuild: revision(n.ServerBuild),
    os: ['linux', 'darwin', 'windows'].includes(system.OS) ? system.OS : null,
    arch: ['arm64', 'amd64', 'arm', '386'].includes(system.Arch)
      ? system.Arch
      : null,
    cpus: numeric(system.CPUs),
    uptimeSeconds: numeric(h.Uptime),
    cpuPercent: numeric(h.CPU),
    availableBytes: numeric(h.Available),
    freeDiskBytes: numeric(h.Free),
    gpuCount: h.GPUs?.length || 0,
    running: (n.Sessions || []).filter((s) => s.Status === 'running').length,
    slots: numeric(n.Capacity?.Limit),
    draining: !!n.Capacity?.Drain,
    capacityError: !!n.CapacityError,
    providers: [
      'Codex',
      'Claude Code',
      'Hermes',
      ...(n.Tools?.includes('Synaxis') ? ['Synaxis'] : []),
    ].map((tool) => {
      const version = h.Versions?.[tool]
      return {
        tool,
        installed: !!n.Tools?.includes(tool),
        tasks: !!n.TaskTools?.includes(tool),
        version: /^\d{1,5}\.\d{1,5}\.\d{1,5}$/.test(version)
          ? String(version)
          : null,
      }
    }),
  }
}
