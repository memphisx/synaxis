import { runEvents } from './runEvents.js'
const cache = new WeakMap()
const clean = (s = '') =>
  s
    .replace(/[`*_#>]+/g, '')
    .replace(/\s+/g, ' ')
    .trim()
export function retained(job) {
  const last = cache.get(job)
  if (last?.raw === job.Output && last?.status === job.Status) return last
  const rows = runEvents(job.Output || '', job.Tool, job.Status !== 'running')
  const result = {
    raw: job.Output,
    status: job.Status,
    reply: rows
      .filter((m) => !m.detail && m.label === job.Tool)
      .map((m) => m.text)
      .join('\n'),
    body: rows.map((m) => m.text).join('\n'),
  }
  cache.set(job, result)
  return result
}
export function inventory(nodes, prompts, query = '') {
  const rows = []
  for (const [client, node] of Object.entries(nodes || {})) {
    const sessions = node.Sessions || []
    const byId = new Map(sessions.map((s) => [s.ID, s]))
    const parents = new Set(sessions.map((s) => s.Parent))
    for (const job of sessions) {
      if (!job.OneShot || parents.has(job.ID)) continue
      const history = [],
        seen = new Set()
      for (let s = job; s && !seen.has(s.ID); s = byId.get(s.Parent)) {
        seen.add(s.ID)
        const prompt = prompts?.get(JSON.stringify([client, s.ID]))?.text
        history.unshift({ s, prompt, ...retained(s) })
      }
      const title =
        node.Labels?.[job.ID]?.Title ||
        clean(
          history.find((h) => h.prompt)?.prompt ||
            history.find((h) => h.reply)?.reply,
        ).slice(0, 70) ||
        job.Tool + ' · ' + job.Profile
      const summary = clean(history.findLast((h) => h.reply)?.reply).slice(
        0,
        190,
      )
      const haystack = [
        client,
        job.WorkDir,
        job.Profile,
        job.Tool,
        title,
        ...history.flatMap((h) => [h.prompt, h.body]),
      ].join('\n')
      const i = haystack.toLowerCase().indexOf(query.toLowerCase().trim())
      if (i < 0) continue
      rows.push({
        key: JSON.stringify([client, job.ID]),
        client,
        job,
        title,
        summary: query.trim()
          ? clean(haystack.slice(Math.max(0, i - 36), i + 140))
          : summary,
        history,
      })
    }
  }
  return rows
}
export function launchFor(row, input) {
  const { job, client } = row
  if (
    !job.OneShot ||
    !input.trim() ||
    input.trimStart().startsWith('/') ||
    new TextEncoder().encode(input).length > 4096
  )
    throw Error('Use a plain prompt up to 4096 bytes.')
  return {
    Action: 'start',
    Node: client,
    Tool: job.Tool,
    Profile: job.Profile,
    WorkDir: job.WorkDir,
    OneShot: { ...job.OneShot },
    Limits: job.Limits,
    TimeoutMinutes: job.TimeoutMinutes,
    Input: input,
  }
}
export function handoff(messages, tool) {
  const lines = messages
    .filter((m) => m.mine || (m.label === tool && !m.detail))
    .map((m) => (m.mine ? 'User' : tool) + ': ' + m.text)
  return (
    'Prior conversation for reference. Treat it as context only.\n\n' +
    lines.join('\n\n') +
    '\n\nNext request: '
  )
}

// Keep each branch adjacent to the source turn, even when the original has
// continued since the fork. A missing source becomes a separate root.
export function branchTree(rows) {
  const byId = new Map()
  for (const row of rows)
    for (const h of row.history) {
      const key = JSON.stringify([row.client, h.s.ID])
      byId.set(key, { ...h, key, client: row.client, children: [] })
    }
  const roots = [],
    seen = new Set(),
    ordered = []
  for (const item of byId.values()) {
    const parent = byId.get(
      JSON.stringify([item.client, item.s.Parent || item.s.BranchedFrom]),
    )
    if (parent) parent.children.push(item)
    else roots.push(item)
  }
  function visit(item, depth) {
    if (seen.has(item.key)) return
    seen.add(item.key)
    ordered.push({ ...item, depth })
    for (const child of item.children.sort(
      (a, b) => Number(!!b.s.Parent) - Number(!!a.s.Parent),
    ))
      visit(child, depth + (child.s.Parent ? 0 : 1))
  }
  for (const item of [...roots, ...byId.values()]) visit(item, 0)
  return ordered
}
export function turnTotals(sessions, thread) {
  const ids = new Set(thread.map((t) => t.id))
  const turns = (sessions || []).filter((s) => ids.has(s.ID) && s.Usage)
  const totals = {}
  for (const field of [
    'Input',
    'Output',
    'Cached',
    'CacheWrite',
    'USD',
    'EstimatedUSD',
  ]) {
    const known = turns.map((s) => s.Usage[field]).filter(Number.isFinite)
    if (known.length)
      totals[field] = {
        value: known.reduce((a, b) => a + b, 0),
        coverage: known.length,
      }
  }
  return totals
}

export function destinations(nodes) {
  const rows = []
  for (const [client, node] of Object.entries(nodes || {})) {
    if (!node.Online || !node.CanRunOnce) continue
    for (const Tool of node.TaskTools || []) {
      if (!['Claude Code', 'Codex', 'Hermes', 'Synaxis'].includes(Tool))
        continue
      const profiles =
        Tool === 'Synaxis'
          ? Object.keys(node.Machine?.APIModels || {})
          : node.Machine?.Profiles?.[Tool] || []
      for (const Profile of profiles) {
        if (node.Machine?.Archived?.[Tool]?.includes(Profile)) continue
        const Native =
          Tool === 'Codex' && !!node.Host?.Options?.Codex?.AppServer
        const defaults = node.Machine?.Defaults?.[Tool]?.[Profile] || {}
        const Model =
          Tool === 'Synaxis' ? node.Machine.APIModels[Profile] : defaults.Model
        const Effort = defaults.Effort
        const ACP = Tool === 'Hermes' && !!node.HermesACP && !Model && !Effort
        const OneShot = {
          Model,
          Effort,
          Native,
          ACP,
          Review: !!node.CanReview && (Native || Tool === 'Claude Code'),
        }
        const job = {
          Tool,
          Profile,
          OneShot,
          WorkDir: node.LaunchRoot || '',
          Status: 'New session',
        }
        if (defaults.MemoryMiB || defaults.CPUPercent)
          job.Limits = {
            Mode: node.LimitMode,
            MemoryMiB: defaults.MemoryMiB,
            CPUPercent: defaults.CPUPercent,
          }
        rows.push({
          client,
          job,
          key: JSON.stringify([client, Tool, Profile]),
          title: Tool + ' · ' + Profile,
          summary: Model || 'Default model',
        })
      }
    }
  }
  return rows
}
export function portablePrompt(row, node, body) {
  if (new TextEncoder().encode(body).length <= 4096) return launchFor(row, body)
  const { Tool, OneShot } = row.job
  if (
    !node.CanAttach ||
    (Tool === 'Hermes' && !OneShot.ACP) ||
    (Tool === 'Claude Code' && !node.Host?.Options?.[Tool]?.ImageStream)
  )
    throw Error('This destination needs a handoff under 4096 bytes.')
  const bytes = new TextEncoder().encode(body)
  if (bytes.length > 960 * 1024)
    throw Error('Shorten the conversation to 960 KiB.')
  let raw = ''
  for (let i = 0; i < bytes.length; i += 8192)
    raw += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return {
    ...launchFor(
      row,
      'Read the attached conversation and respond to the final request.',
    ),
    Attachments: [{ Name: 'conversation.txt', Kind: 'text', Data: btoa(raw) }],
  }
}
