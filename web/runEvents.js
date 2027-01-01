function fileRequest(name, input) {
  if (typeof input?.file_path !== 'string') return
  const label = name + ' request · ' + input.file_path
  if (name === 'Write' && typeof input.content === 'string')
    return { label, text: input.content, detail: true }
  if (
    name === 'Edit' &&
    typeof input.old_string === 'string' &&
    typeof input.new_string === 'string'
  ) {
    const lines = (value, sign) =>
      value ? value.split('\n').map((line) => sign + line) : []
    return {
      label: label + (input.replace_all ? ' · Replace all' : ''),
      text: [
        ...lines(input.old_string, '-'),
        ...lines(input.new_string, '+'),
      ].join('\n'),
      detail: true,
      patch: true,
    }
  }
}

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
  // A Claude stream can contain both deltas and authoritative full blocks.
  // Track provisional text by block so no tool or thinking deltas enter Chat.
  const running = new Map()
  const partial = new Map()
  function dropPartial(index) {
    const row = partial.get(index)
    if (!row) return
    rows.splice(rows.indexOf(row), 1)
    partial.delete(index)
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
    } else if (tool === 'Codex' || tool === 'Synaxis') {
      if (
        e.type === 'agent.delta' &&
        typeof e.id === 'string' &&
        typeof e.text === 'string'
      ) {
        if (!partial.has(e.id)) {
          const row = { label: tool, text: '', detail: false }
          partial.set(e.id, row)
          rows.push(row)
        }
        partial.get(e.id).text += e.text
      }
      if (e.type === 'plan.updated' && Array.isArray(e.plan))
        add('Plan', JSON.stringify(e.plan, null, 2), true)
      if (e.type === 'provider.summary') add('Provider summary', e.text, true)
      if (
        e.type === 'context.updated' &&
        Number.isFinite(e.used) &&
        e.used >= 0 &&
        Number.isFinite(e.limit) &&
        e.limit > 0
      )
        usage.context = Math.round((100 * e.used) / e.limit)

      if (e.type === 'turn.completed' && /^[a-f0-9-]{36}$/i.test(e.turn_id)) {
        const reply = rows.findLast((row) => row.label === 'Codex')
        if (reply) reply.forkPoint = e.turn_id
      }
      if (e.type === 'turn.completed' && e.usage) {
        usage.input = e.usage.input_tokens
        usage.output = e.usage.output_tokens
        usage.cached = e.usage.cached_input_tokens
      }
      if (e.type === 'error' || e.type === 'turn.failed')
        add('Error', e.message || e.error?.message)
      if (
        e.type === 'command.delta' &&
        typeof e.text === 'string' &&
        running.has(e.id)
      ) {
        const row = running.get(e.id)
        if (!row.streaming) {
          row.text += '\n'
          row.streaming = true
        }
        row.text += e.text
      }
      const item = e.item
      if (item?.type === 'command_execution' && typeof item.id === 'string') {
        if (e.type === 'item.started' && !finished && !running.has(item.id)) {
          const row = {
            label: 'Running command',
            text: item.command || 'Command',
            detail: true,
          }
          running.set(item.id, row)
          rows.push(row)
        }
        if (e.type === 'item.completed' && running.has(item.id)) {
          rows.splice(rows.indexOf(running.get(item.id)), 1)
          running.delete(item.id)
        }
      }
      if (
        e.type === 'item.started' &&
        ['subagent', 'mcp_tool_call'].includes(item?.type) &&
        !finished &&
        item.id &&
        !running.has(item.id)
      ) {
        const row = {
          label: item.type === 'subagent' ? 'Subagent running' : 'MCP running',
          text: [item.server, item.tool, item.model]
            .filter(Boolean)
            .join(' · '),
          detail: true,
        }
        running.set(item.id, row)
        rows.push(row)
      }
      if (e.type !== 'item.completed' || !item) continue
      if (running.has(item.id)) {
        rows.splice(rows.indexOf(running.get(item.id)), 1)
        running.delete(item.id)
      }
      const duration = Number.isFinite(item.duration_ms)
        ? ' · ' + (item.duration_ms / 1000).toFixed(1) + 's'
        : ''
      if (item.type === 'agent_message') {
        if (item.text) dropPartial(item.id)
        add(tool, item.text)
      } else if (item.type === 'command_execution')
        add(
          'Command · ' +
            item.status +
            (Number.isInteger(item.exit_code)
              ? ' · exit ' + item.exit_code
              : '') +
            duration,
          [item.command, item.aggregated_output].filter(Boolean).join('\n'),
          true,
        )
      else if (item.type === 'file_change') {
        if (
          Array.isArray(item.changes) &&
          item.changes.every((c) => typeof c?.path === 'string')
        ) {
          for (const change of item.changes) {
            const label = 'File · ' + change.path
            if (typeof change.diff === 'string' && change.diff)
              rows.push({ label, text: change.diff, detail: true, patch: true })
            else
              add(
                label,
                [change.kind, item.status].filter(Boolean).join(' · ') ||
                  'Change reported',
                true,
              )
          }
        } else add('File changes', JSON.stringify(item.changes, null, 2), true)
      } else if (item.type === 'mcp_tool_call')
        add(
          'MCP tool' + duration,
          [item.server, item.tool, item.status].filter(Boolean).join(' · '),
          true,
        )
      else if (item.type === 'subagent')
        add(
          'Subagent · ' + item.status,
          [item.tool, item.model, item.count ? item.count + ' recipients' : '']
            .filter(Boolean)
            .join(' · '),
          true,
        )
    } else if (tool === 'Claude Code') {
      if (e.type === 'system' && e.subtype === 'local_command_output')
        add('Command', e.content)
      if (e.type === 'stream_event') {
        const event = e.event
        if (event?.type === 'message_start') partial.clear()
        if (
          event?.type === 'content_block_delta' &&
          event.delta?.type === 'text_delta' &&
          typeof event.delta.text === 'string'
        ) {
          const key = event.index ?? 0
          if (!partial.has(key)) {
            const row = { label: tool, text: '', detail: false }
            rows.push(row)
            partial.set(key, row)
          }
          partial.get(key).text += event.delta.text
        }
        continue
      }
      if (e.type === 'result') {
        if (!e.is_error && typeof e.result === 'string' && e.result.trim())
          for (const key of partial.keys()) dropPartial(key)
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
        if (b?.type === 'text' && e.type === 'assistant') {
          dropPartial(partial.keys().next().value)
          add(tool, b.text)
          if (
            !e.parent_tool_use_id &&
            typeof b.text === 'string' &&
            b.text.trim() &&
            /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(e.uuid) &&
            !blocks.some((x) => x?.type === 'tool_use')
          )
            rows.at(-1).forkPoint = e.uuid
        }
        if (b?.type === 'tool_use') {
          const request = fileRequest(b.name, b.input)
          if (request) rows.push(request)
          else add('Tool · ' + b.name, JSON.stringify(b.input, null, 2), true)
        }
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
  if (Number.isFinite(usage.context))
    totals.push(usage.context + '% context used')
  if (Number.isFinite(usage.cost)) totals.push('$' + usage.cost.toFixed(4))
  if (totals.length) add('Reported usage', totals.join(' · '))
  return rows
}
