// Preserve hunk coordinates and pair replacement runs without treating
// file headers or the no-newline marker as changed lines.
export function hunkRange(line) {
  const m = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/.exec(line)
  return m ? m.slice(1).map((n) => Number(n ?? 1)) : null
}
export function patchRows(text, split = false) {
  const rows = []
  let old = 1,
    next = 1,
    inside = false,
    removed = [],
    added = []
  function flush() {
    if (split) {
      for (let i = 0; i < Math.max(removed.length, added.length); i++)
        rows.push([removed[i], added[i]])
    } else for (const item of [...removed, ...added]) rows.push([item])
    removed = []
    added = []
  }
  for (const line of text.replace(/\n$/, '').split('\n')) {
    const h = /^@@ -(\d+)(?:,\d+)? \+(\d+)/.exec(line)
    if (line.startsWith('diff --git ')) inside = false
    if (h) {
      old = Number(h[1])
      next = Number(h[2])
      inside = true
    }
    const header =
      h ||
      (!inside && /^(--- |\+\+\+ )/.test(line)) ||
      /^(diff --git |index |\\ )/.test(line)
    if (!header && line.startsWith('-')) {
      if (added.length) flush()
      removed.push({ old: old++, line, kind: 'removed' })
    } else if (!header && line.startsWith('+'))
      added.push({ next: next++, line, kind: 'added' })
    else {
      flush()
      if (header || !line.startsWith(' ')) rows.push([{ line, kind: 'meta' }])
      else if (split)
        rows.push([
          { old: old++, line },
          { next: next++, line },
        ])
      else rows.push([{ old: old++, next: next++, line }])
    }
  }
  flush()
  return rows
}

export function gitChanges(text) {
  return text
    .split(/(?=^diff --git )/m)
    .filter(Boolean)
    .map((patch) => ({
      path:
        /^\+\+\+ b\/(.+)$/m.exec(patch)?.[1] ||
        /^--- a\/(.+)$/m.exec(patch)?.[1] ||
        patch.split('\n')[0],
      text: patch,
      patch: true,
      source: 'Git',
    }))
}
export function reviewItems(messages, tool) {
  const changes = [],
    activity = [],
    artifacts = [],
    plans = new Map()
  for (const m of messages) {
    if (m.detail) {
      activity.push(m)
      const edit = /^(File|Edit request|Write request) · (.+)$/.exec(m.label)
      if (edit)
        changes.push({
          ...m,
          path: edit[2].replace(/ · Replace all$/, ''),
          source: edit[1] === 'File' ? 'Reported' : 'Proposed',
        })
      if (m.label === 'Plan' || m.label === 'Tool · TodoWrite') {
        try {
          const value = JSON.parse(m.text)
          const steps = value.todos || value.plan || value
          if (Array.isArray(steps))
            plans.set(
              m.turn,
              steps.filter((s) => typeof (s?.step ?? s?.content) === 'string'),
            )
        } catch {}
      }
    }
    if (m.label !== tool || m.mine || m.detail) continue
    for (const match of m.text.matchAll(
      /!\[[^\]]*\]\(data:(image\/(?:png|jpeg|webp)|application\/pdf);base64,([a-zA-Z0-9+/]+=*)\)/g,
    )) {
      artifacts.push({
        path: 'Output ' + (artifacts.length + 1) + '.' + match[1].split('/')[1],
        media: match[2],
        mime: match[1],
        turn: m.turn,
      })
    }
    for (const block of m.text.matchAll(
      /^```([\w+-]+)[^\n]*\n([\s\S]*?)^```\s*$/gm,
    )) {
      const lang = block[1].toLowerCase()
      artifacts.push({
        path: 'Block ' + (artifacts.length + 1) + '.' + lang,
        lang,
        text: block[2],
        turn: m.turn,
      })
    }
  }
  return {
    changes,
    activity,
    artifacts,
    plan: [...plans.values()].at(-1) || [],
  }
}

export function matchPath(query, path) {
  const chars = [...query.toLowerCase()]
  let i = 0
  for (const c of path.toLowerCase()) if (c === chars[i]) i++
  return chars.length === i
}

export async function inspect(
  api,
  job,
  node,
  Operation,
  Input = '',
  BranchRef = '',
  versions = {},
) {
  const RequestID = Array.from(
    crypto.getRandomValues(new Uint8Array(16)),
    (v) => v.toString(16).padStart(2, '0'),
  ).join('')
  const cmd = {
    Node: node,
    Action: 'session-files',
    ID: job.ID,
    RequestID,
    Operation,
    Input,
    BranchRef,
    Version: versions.version,
    Expected: versions.expected,
    Hunk: versions.hunk,
  }
  await api(cmd)
  for (let i = 0; i < 36; i++) {
    await new Promise((r) => setTimeout(r, i < 4 ? 120 : 300))
    const raw = await api({ ...cmd, Operation: 'poll' })
    if (!raw) continue
    const page = JSON.parse(raw)
    if (page.Request !== RequestID || page.ID !== job.ID || page.Missing)
      throw Error(
        'Unavailable. Check the path, permissions and 128 KiB preview limit.',
      )
    if (Operation === 'media') return { media: page.Data }
    const text = new TextDecoder().decode(
      Uint8Array.from(atob(page.Data || ''), (c) => c.charCodeAt(0)),
    )
    return { text, version: page.Version }
  }
  throw Error('Client did not respond. Try again.')
}

let downloads
if (typeof window !== 'undefined')
  window.addEventListener('message', (event) => {
    if (
      event.data === 'synaxis-chat-downloads' &&
      event.ports?.length === 1 &&
      !event.source &&
      /Android.*; wv\)/.test(navigator.userAgent)
    )
      downloads = event.ports[0]
  })
export function nativeDownload(name, text) {
  if (!downloads) return false
  const data = JSON.stringify({ name, text })
  if (data.length > 1048576) return false
  downloads.postMessage(data)
  return true
}
