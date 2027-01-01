const codex = [
  'apps',
  'experimental',
  'fork',
  'hooks',
  'permissions',
  'plugins',
  'compact',
  'goal',
  'mcp',
  'models',
  'rename',
  'review',
  'skills',
  'status',
  'usage',
]
export function chatCommands(job) {
  const tool = job.Tool
  const names = new Set(job.ChatState?.Commands || [])
  if (tool === 'Codex' && job.OneShot?.Native)
    for (const n of codex) names.add(n)
  if (tool === 'Claude Code' || tool === 'Codex') {
    names.add('model')
    names.add('new')
  }
  return [...names].sort()
}

export function chatAction(job, text, image) {
  if (job.OneShot && job.Tool !== 'Synaxis' && text.trim() === '/')
    return { error: 'Choose a command first.' }
  const match = /^\/([\w.:-]+)(?:[ \t]+|$)/.exec(text)
  if (!match || !job.OneShot || job.Tool === 'Synaxis') return {}
  const name = match[1],
    arg = text.slice(match[0].length).trim()
  if (image) return { error: 'Send images separately from commands.' }
  if (name === 'new' && ['Claude Code', 'Codex'].includes(job.Tool))
    return { fresh: arg }
  if (name === 'model' && ['Claude Code', 'Codex'].includes(job.Tool)) {
    if (!arg) return { choose: true }
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._:/+-]{0,127}$/.test(arg))
      return { error: 'Choose a model or type a model ID.' }
    return { model: arg === 'default' ? '' : arg }
  }
  if (job.Tool === 'Codex') {
    if (!job.OneShot.Native)
      return {
        error:
          'This Codex session uses exec. Commands need an App Server conversation.',
      }
    if (name === 'fork' && arg && /^[a-f0-9-]{36}$/i.test(arg)) return {}
    if (name === 'rename' && !arg)
      return { error: 'Enter a conversation name after /rename.' }
    if (
      arg &&
      codex.includes(name) &&
      !['goal', 'review', 'rename'].includes(name)
    )
      return { error: '/' + name + ' takes no arguments here.' }
    return {}
  }
  if (job.Tool === 'Hermes' && !job.OneShot.ACP)
    return { error: 'Hermes commands require an ACP conversation.' }
  if (job.Tool === 'Hermes' && job.OneShot.ACP) return {}
  if (!chatCommands(job).includes(name))
    return {
      error:
        '/' +
        name +
        ' is unavailable in this ' +
        job.Tool +
        ' JSON session. Type / to see available commands.',
    }
  return {}
}
