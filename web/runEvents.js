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
    if (tool === 'Hermes') {
      if (e.type === 'text' && typeof e.text === 'string') {
        if (rows.at(-1)?.label === tool) rows.at(-1).text += e.text
        else rows.push({ label: tool, text: e.text, detail: false })
      }
      if (e.type === 'tool_use')
        add('Tool · ' + e.name, JSON.stringify(e.input ?? {}, null, 2), true)
      if (e.type === 'tool_result')
        add(
          (e.is_error ? 'Tool error · ' : 'Tool result · ') + e.name,
          e.output || '(no output)',
          true,
        )
      if (e.type === 'result') {
        usage.input = e.tokens?.input
        usage.output = e.tokens?.output
        usage.cached = e.tokens?.cache_read
        usage['cache write'] = e.tokens?.cache_write
        if (e.exit_code !== 0)
          add('Error', e.error || 'Hermes exited with code ' + e.exit_code)
        if (typeof e.text === 'string' && e.text.trim()) {
          const streamed = rows
            .filter((r) => r.label === tool)
            .map((r) => r.text)
            .join('')
          if (!streamed) add(tool, e.text)
          else if (streamed !== e.text) {
            for (let i = rows.length - 1; i >= 0; i--)
              if (rows[i].label === tool) rows.splice(i, 1)
            add(tool, e.text)
          }
        }
      }
    } else if (tool === 'Codex') {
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
  for (const k of ['input', 'output', 'cached', 'cache write'])
    if (Number.isFinite(usage[k]))
      totals.push(usage[k].toLocaleString() + ' ' + k + ' tokens')
  if (Number.isFinite(usage.cost)) totals.push('$' + usage.cost.toFixed(4))
  if (totals.length) add('Reported usage', totals.join(' · '))
  return rows
}
