// Only accept bytes delivered to the terminal renderer. Never subscribe to input.
export function recording(
  width,
  height,
  start = performance.now(),
  limit = 4 * 1024 * 1024,
) {
  const lines = [JSON.stringify({ version: 2, width, height })]
  const decoder = new TextDecoder()
  const encoder = new TextEncoder()
  let size = lines[0].length + 1
  function append(type, text, now) {
    if (!text) return true
    const line = JSON.stringify([
      Math.max(0, Math.round(now - start)) / 1000,
      type,
      text,
    ])
    const bytes = encoder.encode(line).length + 1
    if (size + bytes > limit || lines.length >= 50000) return false
    size += bytes
    lines.push(line)
    return true
  }
  return {
    write(bytes, cols, rows, now = performance.now()) {
      if (width !== cols || height !== rows) {
        if (!append('r', cols + 'x' + rows, now)) return false
        width = cols
        height = rows
      }
      return append('o', decoder.decode(bytes, { stream: true }), now)
    },
    export() {
      return lines.join('\n') + '\n'
    },
    get empty() {
      return lines.length === 1
    },
  }
}
