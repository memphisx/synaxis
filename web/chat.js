// Full-screen CLIs can redraw older lines. Keep the current screen on redraw.
export function chatMessages(turns, output) {
  const rows = []
  let previous = ''
  function append(screen) {
    const text = screen.startsWith(previous)
      ? screen.slice(previous.length)
      : screen
    if (text.trim()) rows.push({ text: text.trimEnd().replace(/^\n+/, '') })
    previous = screen
  }
  for (const turn of turns) {
    append(turn.before)
    rows.push({ mine: true, text: turn.text })
  }
  append(output)
  return rows
}

export function filterChat(messages, query) {
  const needle = query.trim().toLowerCase()
  if (!needle) return messages
  return messages.filter(({ label, text, mine }) =>
    [mine ? 'You' : label, text].some((value) =>
      value?.toLowerCase().includes(needle),
    ),
  )
}

export function chatExport(messages, tool) {
  return (
    messages
      .map(
        ({ mine, label, text }) =>
          '[' + (mine ? 'You' : label || tool) + ']\n' + text,
      )
      .join('\n\n') + '\n'
  )
}

// Include only retained conversation text through the selected reply.
export function forkDraft(messages, reply, tool) {
  const end = messages.indexOf(reply)
  if (end < 0 || reply.detail || reply.label !== tool) return ''
  const rows = messages
    .slice(0, end + 1)
    .filter((m) => !m.detail && (m.mine || m.label === tool))
  return (
    'Previous conversation for reference:\n\n' +
    chatExport(rows, tool) +
    '\nNext request: '
  )
}

// Only match the active footer. A later reply ends picker mode.
export function codexResumePicker(text) {
  return /(?:^|\n)\s*enter\s+resume\s+esc\s+start new\s+\^c\s+quit(?:\s+tab focus sort\/filter)?(?:\s+←\/→ change option)?(?:\s+\^o comfortable view)?(?:\s+\^t transcript)?(?:\s+\^e expand)?(?:\s+↑\/↓ browse)?\s*$/i.test(
    text.slice(-600),
  )
}

// Codex draws its own hanging indents, even when xterm has more columns.
// Reflow only bullet prose. Keep terminal formatting for code, lists and diffs.
export function codexScreen(text) {
  if (codexResumePicker(text)) return []
  text = text.replace(/^(?:[ \t]*\n)+/, '')
  const lines = text.split('\n')
  if (!lines.some((l) => /^• /.test(l))) return [{ text }]
  const messages = []
  let body = [],
    fenced = false
  function flush() {
    const value = body.join('\n').trimEnd()
    if (value.trim()) messages.push({ text: value })
    body = []
  }
  for (const line of lines) {
    if (/^\s*(```|~~~)/.test(line)) fenced = !fenced
    if (fenced || /^\s*(```|~~~)/.test(line)) {
      body.push(line)
      continue
    }
    if (/^• /.test(line)) {
      flush()
      body.push(line.slice(2))
      continue
    }
    if (/^› /.test(line)) {
      flush()
      messages.push({
        label: 'Terminal prompt',
        text: line.slice(2),
        detail: true,
      })
      continue
    }
    if (/^\s*[▸▶] /.test(line)) {
      flush()
      messages.push({
        label: 'Activity',
        text: line.trim().slice(2),
        detail: true,
      })
      continue
    }
    const last = body.at(-1)
    if (
      last &&
      /^  [\p{L}\p{N}@]/u.test(line) &&
      !/^  (?:\d+[.)] |(?:const|let|func|import|return|var|def|if|for) )/.test(
        line,
      ) &&
      !/^\s|^[+\-#|>]/.test(last) &&
      !/[;:{}]$/.test(last) &&
      !line.includes('  ', 2)
    ) {
      body[body.length - 1] += (last.endsWith('-') ? '' : ' ') + line.slice(2)
    } else body.push(line)
  }
  flush()
  return messages
}
