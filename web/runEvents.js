// Decode the raw PTY replay window, before xterm wraps long JSON lines.
// Ignore incomplete records at either edge and keep unknown formats in Terminal.
export function runEvents(raw, tool, finished = false) {
  const text = new TextDecoder().decode(
    Uint8Array.from(raw, (c) => c.charCodeAt(0)),
  )
  const rows = [],
    usage = {}
  const add = (label, text, detail = false) => {
    if (typeof text === 'string' && text.trim())
      rows.push({ label, text, detail })
  }
  const lines = text.split('\n')
  if (!finished) lines.pop()
  for (const line of lines) {
    let e
    try {
      e = JSON.parse(line)
    } catch {
      if (!line.trimStart().startsWith('{')) add('CLI output', line, true)
      continue
    }
    if (!e || typeof e !== 'object') continue
    if (tool === 'Codex') {
      if (e.type === 'turn.completed' && e.usage) {
        usage.input = e.usage.input_tokens
        usage.output = e.usage.output_tokens
        usage.cached = e.usage.cached_input_tokens
      }
      if (e.type === 'error' || e.type === 'turn.failed')
        add('Error', e.message || e.error?.message)
      const item = e.item
      if (e.type !== 'item.completed' || !item) continue
      if (item.type === 'agent_message') add(tool, item.text)
      else if (item.type === 'command_execution')
        add(
          'Command · ' + item.status,
          [item.command, item.aggregated_output].filter(Boolean).join('\n'),
          true,
        )
      else if (item.type === 'file_change')
        add('File changes', JSON.stringify(item.changes, null, 2), true)
      else if (item.type === 'mcp_tool_call') add('MCP tool', item.tool, true)
    } else if (tool === 'Claude Code') {
      if (e.type === 'result') {
        usage.input = e.usage?.input_tokens
        usage.output = e.usage?.output_tokens
        usage.cached = e.usage?.cache_read_input_tokens
        usage.cost = e.total_cost_usd
        if (!rows.some((r) => r.text === e.result))
          add(e.is_error ? 'Error' : tool, e.result)
      }
      const blocks = e.message?.content
      if (!Array.isArray(blocks)) continue
      for (const b of blocks) {
        if (b?.type === 'text' && e.type === 'assistant') add(tool, b.text)
        if (b?.type === 'tool_use')
          add('Tool · ' + b.name, JSON.stringify(b.input, null, 2), true)
        if (b?.type === 'tool_result')
          add(
            'Tool result',
            typeof b.content === 'string'
              ? b.content
              : JSON.stringify(b.content, null, 2),
            true,
          )
      }
    }
  }
  const totals = []
  for (const k of ['input', 'output', 'cached'])
    if (Number.isFinite(usage[k]))
      totals.push(usage[k].toLocaleString() + ' ' + k + ' tokens')
  if (Number.isFinite(usage.cost)) totals.push('$' + usage.cost.toFixed(4))
  if (totals.length) add('Reported usage', totals.join(' · '))
  return rows
}
