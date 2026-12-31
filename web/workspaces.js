export function withinRoot(path, root) {
  if (!root || path === root) return true
  return (
    path.startsWith(root + '/') &&
    path
      .slice(root.length + 1)
      .split('/')
      .every((part) => part && !part.startsWith('.'))
  )
}

export function recentWorkspaces(node) {
  const paths = new Set()
  for (const session of [...(node.Sessions || [])].reverse()) {
    const path = session.WorkDir
    if (
      path &&
      session.Status !== 'failed' &&
      withinRoot(path, node.LaunchRoot)
    )
      paths.add(path)
  }
  return [...paths].slice(0, 8)
}

export function projectRoleIssue(role, node) {
  if (!node || node.Online === false) return 'Client offline'
  if (!node.Tools?.includes(role.Tool)) return 'Harness unavailable'
  if (node.Machine?.Archived?.[role.Tool]?.includes(role.Profile))
    return 'Profile archived'
  if (role.WorkDir && !node.CanSetWorkDir) return 'Custom folders disabled'
  if (
    role.WorkDir &&
    (!role.WorkDir.startsWith('/') ||
      !withinRoot(role.WorkDir, node.LaunchRoot))
  )
    return 'Folder outside launch root'
  return ''
}

export function projectPresets(projects, node) {
  if (!node) return []
  return projects
    .filter((p) => !p.Archived)
    .flatMap((project) =>
      (project.Team || [])
        .filter((role) => role.Client === node.Name)
        .map((role) => {
          const reason = projectRoleIssue(role, node)
          return {
            label: [
              project.Name,
              role.Role === role.Tool ? '' : role.Role,
              role.Tool + ' / ' + role.Profile,
            ]
              .filter(Boolean)
              .join(' · '),
            role,
            project,
            reason,
            disable: !!reason,
          }
        }),
    )
}

export function projectSessions(project, nodes) {
  const paths = new Map()
  function add(client, path) {
    if (!client || !path) return
    if (!paths.has(client)) paths.set(client, new Set())
    paths.get(client).add(path)
  }
  add(project?.Folder?.Client, project?.Folder?.Path)
  for (const role of project?.Team || []) add(role.Client, role.WorkDir)
  const matches = []
  for (const [client, dirs] of paths) {
    const node = nodes[client]
    if (!node?.Online) continue
    for (const session of node.Sessions || []) {
      if (session.Status === 'running' && dirs.has(session.WorkDir))
        matches.push({
          client,
          session,
          title:
            node.Labels?.[session.ID]?.Title ||
            session.Tool + ' · ' + session.ID.slice(-6),
        })
    }
  }
  return matches
}
