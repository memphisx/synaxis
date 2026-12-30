export function githubProject(value) {
  const match =
    /^(?:(?:https:\/\/github\.com\/|git@github\.com:))([a-z0-9][a-z0-9-]{0,38})\/([a-z0-9._-]{1,104})\/?$/i.exec(
      value || '',
    )
  if (!match) return ''
  const repo = match[2].replace(/\.git$/i, '')
  if (!repo || /^\.+$/.test(repo) || repo.length > 100) return ''
  return 'https://github.com/' + match[1] + '/' + repo
}

export function reviewLinks(repository, base, handoff) {
  const project = githubProject(repository)
  function branch(v) {
    return (
      typeof v === 'string' &&
      v.length <= 200 &&
      !v.includes('..') &&
      v
        .split('/')
        .every(
          (part) =>
            /^[a-zA-Z0-9_-][a-zA-Z0-9._-]*$/.test(part) &&
            !part.endsWith('.') &&
            !part.endsWith('.lock'),
        )
    )
  }
  if (
    !project ||
    !branch(base) ||
    !/^([a-f0-9]{40}|[a-f0-9]{64})$/.test(handoff.Head)
  )
    return null
  const url = project + '/compare/' + base + '...'
  return {
    project,
    commit: url + handoff.Head,
    proposal:
      branch(handoff.Branch) && handoff.Branch !== base
        ? url + handoff.Branch + '?expand=1'
        : '',
  }
}
