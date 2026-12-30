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

export function projectPresets(projects, node) {
  if (!node) return []
  return projects
    .filter((project) => !project.Archived)
    .flatMap((project) =>
      (project.Team || [])
        .filter((role) => role.Client === node.Name)
        .map((role) => ({
          label: [
            project.Name,
            role.Role,
            role.Tool + ' / ' + role.Profile,
          ].join(' · '),
          role,
          project,
          disable:
            !node.Tools?.includes(role.Tool) ||
            (Boolean(role.WorkDir) &&
              (!node.CanSetWorkDir ||
                !withinRoot(role.WorkDir, node.LaunchRoot))) ||
            node.Machine?.Archived?.[role.Tool]?.includes(role.Profile) ===
              true,
        })),
    )
}
