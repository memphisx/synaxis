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

// This is an explicit, read-only public lookup. Never use apiFetch or attach
// the Synaxis bearer token to third-party requests.
export async function publicPulls(repository, number, signal) {
  const project = githubProject(repository)
  if (
    !project ||
    (number !== null && (!Number.isSafeInteger(number) || number <= 0))
  )
    throw Error('Choose a GitHub repository and a valid pull request.')
  const api =
    project.replace('https://github.com/', 'https://api.github.com/repos/') +
    '/pulls'
  async function read(path) {
    const res = await fetch(api + path, {
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      redirect: 'error',
      cache: 'no-store',
      signal,
    })
    if (!res.ok)
      throw Error(
        {
          404: 'Repository or pull request not found. Only public repositories are supported.',
          403: 'GitHub refused the request. Check public access or try later.',
          429: 'GitHub rate limit reached. Try later.',
        }[res.status] || 'GitHub is unavailable. Try again later.',
      )
    return res.json()
  }
  if (number === null) {
    const items = await read(
      '?state=open&sort=updated&direction=desc&per_page=20',
    )
    return items
      .filter((i) => Number.isSafeInteger(i.number) && i.number > 0)
      .map((i) => ({
        number: i.number,
        title: i.title,
        author: i.user?.login,
        draft: i.draft,
      }))
  }
  const info = await read('/' + number)
  const [files, reviews] = await Promise.all([
    read('/' + number + '/files?per_page=30'),
    read('/' + number + '/reviews?per_page=30'),
  ])
  const current = await read('/' + number)
  if (current.head.sha !== info.head.sha || current.base.sha !== info.base.sha)
    throw Error(
      'The branch changed during review. Reload to see the new revision.',
    )
  return {
    number,
    title: current.title,
    state: current.merged
      ? 'Merged'
      : current.state === 'closed'
        ? 'Closed'
        : current.draft
          ? 'Draft'
          : 'Open',
    url: project + '/pull/' + number,
    head: current.head.sha,
    branch: current.head.ref,
    base: current.base.ref,
    total: current.changed_files,
    files: files.map((f) => ({
      name: f.filename,
      plus: f.additions,
      minus: f.deletions,
      patch: f.patch?.slice(0, 32768),
      partial: f.patch?.length > 32768,
    })),
    reviews: reviews
      .filter((r) => r.state !== 'PENDING')
      .map((r) => ({
        id: r.id,
        author: r.user?.login,
        state: r.state,
        body: r.body?.slice(0, 1200),
        current: r.commit_id === current.head.sha,
      })),
  }
}
