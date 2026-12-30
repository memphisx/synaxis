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
