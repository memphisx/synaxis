// One storage entry per snapshot. Only the expiry and format are public.
const prefix = 'synaxis.snapshot.v1.'
const utf8 = new TextEncoder()
const maxBytes = 256 * 1024
const encode = (bytes) => {
  let s = ''
  for (let i = 0; i < bytes.length; i += 8192)
    s += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return btoa(s)
}
const decode = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
async function key(passphrase, salt) {
  const base = await crypto.subtle.importKey(
    'raw',
    utf8.encode(passphrase),
    'PBKDF2',
    false,
    ['deriveKey'],
  )
  return crypto.subtle.deriveKey(
    { name: 'PBKDF2', hash: 'SHA-256', iterations: 600000, salt },
    base,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt'],
  )
}
export function snapshots(storage, now = Date.now()) {
  const rows = []
  for (let i = storage.length - 1; i >= 0; i--) {
    const id = storage.key(i)
    if (!id?.startsWith(prefix)) continue
    const expires = Number(id.slice(prefix.length).split('.')[0])
    if (!Number.isSafeInteger(expires) || expires <= now) storage.removeItem(id)
    else rows.push({ id, expires })
  }
  return rows.sort((a, b) => a.expires - b.expires)
}
export async function saveSnapshot(storage, text, password, days) {
  if (
    !text.trim() ||
    utf8.encode(text).length > maxBytes ||
    password.length < 12 ||
    ![1, 7, 30].includes(days)
  )
    throw Error('Invalid snapshot')
  const id = prefix + (Date.now() + days * 86400000) + '.' + crypto.randomUUID()
  const salt = crypto.getRandomValues(new Uint8Array(16))
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const sealed = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv, additionalData: utf8.encode(id) },
    await key(password, salt),
    utf8.encode(text),
  )
  storage.setItem(
    id,
    JSON.stringify([encode(salt), encode(iv), encode(new Uint8Array(sealed))]),
  )
  return id
}
export async function readSnapshot(storage, id, password) {
  if (!snapshots(storage).some((row) => row.id === id))
    throw Error('Unavailable')
  const raw = storage.getItem(id)
  const [salt, iv, body] = JSON.parse(raw).map(decode)
  const plain = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv, additionalData: utf8.encode(id) },
    await key(password, salt),
    body,
  )
  if (
    storage.getItem(id) !== raw ||
    !snapshots(storage).some((row) => row.id === id)
  )
    throw Error('Unavailable')
  return new TextDecoder().decode(plain)
}

// One encrypted notebook per origin. Never silently overwrite another tab.
export const draftSlot = 'synaxis.drafts.v1'
export async function unlockDrafts(storage, password) {
  if (password.length < 12) throw Error('Choose at least 12 characters.')
  let previous = storage.getItem(draftSlot)
  const salt = previous
    ? decode(JSON.parse(previous)[0])
    : crypto.getRandomValues(new Uint8Array(16))
  const cipher = await key(password, salt),
    aad = utf8.encode(draftSlot)
  const items = new Map()
  if (previous) {
    const [, iv, body] = JSON.parse(previous).map(decode)
    const data = await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv, additionalData: aad },
      cipher,
      body,
    )
    for (const [k, v] of JSON.parse(new TextDecoder().decode(data)))
      items.set(k, v)
  }
  let generation = 0
  async function save(id, row) {
    if (row) items.set(id, row)
    else items.delete(id)
    const revision = ++generation
    const bytes = utf8.encode(JSON.stringify([...items]))
    if (bytes.length > 3 * 1024 * 1024)
      throw Error('Drafts exceed 3 MiB. Remove older drafts.')
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const data = await crypto.subtle.encrypt(
      { name: 'AES-GCM', iv, additionalData: aad },
      cipher,
      bytes,
    )
    if (revision !== generation) return
    if (storage.getItem(draftSlot) !== previous)
      throw Error('Storage changed in another tab. Unlock again.')
    const next = JSON.stringify([
      encode(salt),
      encode(iv),
      encode(new Uint8Array(data)),
    ])
    storage.setItem(draftSlot, next)
    previous = next
  }
  if (!previous) await save('', null)
  return { items, save, current: () => storage.getItem(draftSlot) === previous }
}
