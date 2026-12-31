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
    ['overview', 'clients', 'history', 'approvals', 'projects'].find(
      (name) => event.notification.tag === 'synaxis-' + name,
    ) || 'inbox'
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

self.addEventListener('push', (event) => {
  const destination = event.data?.text()
  const messages = {
    clients: 'A machine needs attention. Open Clients to review usage.',
    projects:
      'A budget threshold was reached. Open Projects to review spending.',
    history: 'A watched session ended. Open History to review it.',
  }
  const page = Object.hasOwn(messages, destination) ? destination : 'inbox'
  event.waitUntil(
    self.registration.showNotification('Synaxis', {
      body: messages[page] || 'Open Synaxis to review new activity.',
      icon: '/icon-192.png',
      tag: 'synaxis-' + page,
    }),
  )
})
