export function checkBatch(batch) {
  if (
    batch.length > 8 ||
    batch.reduce((n, f) => n + f.Data.length, 0) > 1280 * 1024
  )
    throw Error(
      'Attach up to 8 files with a combined size of 960 KiB after preparation.',
    )
  return batch
}
export async function prepareFile(file, tool) {
  const Name = file.name
  if (
    !Name ||
    /[\\/\x00-\x1f\u202a-\u202e\u2066-\u2069]/.test(Name) ||
    new TextEncoder().encode(Name).length > 255
  )
    throw Error('Choose a plain filename up to 255 bytes.')
  if (!file.size || file.size > 12 * 1024 ** 2)
    throw Error('Choose a nonempty file under 12 MiB.')
  if (
    ['image/png', 'image/jpeg'].includes(file.type) ||
    /\.(png|jpe?g)$/i.test(Name)
  ) {
    const url = URL.createObjectURL(file)
    try {
      const img = new Image()
      img.src = url
      await img.decode()
      const canvas = document.createElement('canvas')
      const scale = Math.min(1, 1600 / Math.max(img.width, img.height))
      canvas.width = Math.max(1, Math.round(img.width * scale))
      canvas.height = Math.max(1, Math.round(img.height * scale))
      const ctx = canvas.getContext('2d')
      ctx.fillStyle = 'white'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
      for (const q of [0.9, 0.75, 0.55, 0.35]) {
        const Data = canvas.toDataURL('image/jpeg', q)
        if (
          Data.startsWith('data:image/jpeg;base64,') &&
          Data.length <= 512 * 1024
        )
          return { Name, Kind: 'image', Data }
      }
      throw Error('Choose a smaller image.')
    } finally {
      URL.revokeObjectURL(url)
    }
  }
  if (file.size > 960 * 1024) throw Error('Documents must be under 960 KiB.')
  const data = new Uint8Array(await file.arrayBuffer())
  const pdf = new TextDecoder().decode(data.slice(0, 5)) === '%PDF-'
  if (pdf && tool !== 'Claude Code')
    throw Error('PDF input is available on Claude Code.')
  if (!pdf) {
    try {
      if (data.includes(0)) throw Error()
      new TextDecoder('utf-8', { fatal: true }).decode(data)
    } catch {
      throw Error(
        'Choose UTF-8 text, source code, a JPEG, PNG or supported PDF.',
      )
    }
  }
  let raw = ''
  for (let i = 0; i < data.length; i += 8192)
    raw += String.fromCharCode(...data.subarray(i, i + 8192))
  return { Name, Kind: pdf ? 'pdf' : 'text', Data: btoa(raw) }
}
