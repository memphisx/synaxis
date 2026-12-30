export const promptBytes = (text) => new TextEncoder().encode(text).length

export async function readTextArtifact(file) {
  if (!file.size || file.size > 4096)
    throw new Error('Choose a nonempty text file under 4096 bytes.')
  const name = file.name
  if (!name || /[\x00-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069/\\]/.test(name))
    throw new Error('Choose a file with a plain filename.')
  let text
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(
      await file.arrayBuffer(),
    )
  } catch {
    throw new Error('Could not read this file as UTF-8 text.')
  }

  if (!text.trim() || /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/.test(text))
    throw new Error('Choose plain text without binary or control characters.')
  return { name, text }
}
export async function readPromptFile(file) {
  const { name, text: raw } = await readTextArtifact(file)
  const text = raw.replace(/\r\n?/g, '\n').replace(/\t/g, '    ')
  const longest = Math.max(0, ...(text.match(/`+/g) || []).map((s) => s.length))
  const fence = '`'.repeat(Math.max(3, longest + 1))
  return (
    'File ' +
    name +
    '\n' +
    fence +
    '\n' +
    text +
    (text.endsWith('\n') ? '' : '\n') +
    fence
  )
}

export function appendFile(draft, block) {
  return draft + (draft ? '\n\n' : '') + block
}
