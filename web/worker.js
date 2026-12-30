// The production build injects an explicit allowlist of static app files.
const shell = __SHELL__
const cacheName = 'synaxis-shell-' + __VERSION__
self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(cacheName).then((cache) => cache.addAll(shell)))
})
self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      for (const key of await caches.keys()) {
        if (key.startsWith('synaxis-shell-') && key !== cacheName)
          await caches.delete(key)
      }
      await self.clients.claim()
    })(),
  )
})
self.addEventListener('fetch', (event) => {
  const request = event.request
  const url = new URL(request.url)
  if (
    request.method !== 'GET' ||
    url.origin !== self.location.origin ||
    url.search ||
    request.headers.has('Authorization') ||
    !shell.includes(url.pathname)
  )
    return
  event.respondWith(
    (async () => {
      const cache = await caches.open(cacheName)
      if (url.pathname === '/') {
        try {
          return await fetch(request)
        } catch {
          return (await cache.match('/')) || Response.error()
        }
      }
      return (await cache.match(request)) || fetch(request)
    })(),
  )
})
self.addEventListener('notificationclick', (event) => {
  const page =
    event.notification.tag === 'synaxis-projects'
      ? 'projects'
      : event.notification.tag === 'synaxis-approvals'
        ? 'approvals'
        : 'inbox'
  event.notification.close()
  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({ type: 'window' })
      const app = windows.find((client) => new URL(client.url).pathname === '/')
      if (!app) return self.clients.openWindow('/#' + page)
      await app.focus()
      app.postMessage(page)
    })(),
  )
})
