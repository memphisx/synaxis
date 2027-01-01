import { Unzip, UnzipInflate } from 'fflate'
// Never extract to a filesystem. Bound bytes actually inflated, independently
// of size declarations inside the archive.
export function unpack(bytes) {
  if (bytes.length > 2 * 1024 * 1024) throw Error('Choose a ZIP up to 2 MiB.')
  let total = 0,
    count = 0
  const files = []
  const unzip = new Unzip((entry) => {
    if (++count > 64) throw Error('Too many archive entries.')
    if (entry.name.endsWith('/')) return
    const parts = entry.name.split('/')
    if (
      parts.some((p) => !p || p.startsWith('.') || p.includes('\\')) ||
      /\.(key|pem|jks|pfx|p12|zip|keystore)$/i.test(entry.name)
    )
      throw Error(
        'Remove hidden, nested or private files before attaching this ZIP.',
      )
    if (files.length >= 8)
      throw Error('Choose an archive with up to eight files.')
    const chunks = []
    entry.ondata = (error, chunk, final) => {
      if (error) throw error
      total += chunk.length
      if (total > 960 * 1024) throw Error('Expanded archive exceeds 960 KiB.')
      chunks.push(chunk)
      if (final) files.push(new File(chunks, parts.join(' · ')))
    }
    entry.start()
  })
  unzip.register(UnzipInflate)
  for (let offset = 0; offset < bytes.length; offset += 1024)
    unzip.push(
      bytes.subarray(offset, offset + 1024),
      offset + 1024 >= bytes.length,
    )
  if (!files.length) throw Error('No files in this archive.')
  return files
}
