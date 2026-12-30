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
