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
