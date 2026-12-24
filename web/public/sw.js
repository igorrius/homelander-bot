/*
 * Homelander service worker. It makes the app installable, shows an offline
 * page when a navigation fails and an update page while the service restarts
 * and a proxy answers for it; it caches nothing else. API answers,
 * page files, MCP and OAuth always go to the network untouched.
 *
 * Web Push (later) adds its 'push' and 'notificationclick' listeners here.
 * Bump CACHE when offline.html or updating.html changes.
 */
const CACHE = 'homelander-offline-v2'
const OFFLINE_URL = '/offline.html'
const UPDATING_URL = '/updating.html'
const BYPASS = ['/api', '/site', '/mcp', '/oauth', '/telegram', '/healthz']

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll([OFFLINE_URL, UPDATING_URL]))
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

/** Only same-site page loads outside the bypassed paths are ours. */
function handles(request) {
  if (request.mode !== 'navigate' || request.method !== 'GET') return false
  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return false
  return !BYPASS.some((p) => url.pathname === p || url.pathname.startsWith(p + '/'))
}

/** A proxy's word that the service behind it does not answer; our own pages never use these (see lib/outage.ts). */
function isGatewayStatus(status) {
  return (status >= 502 && status <= 504) || (status >= 520 && status <= 530)
}

self.addEventListener('fetch', (event) => {
  if (!handles(event.request)) return
  event.respondWith(
    fetch(event.request).then(
      (res) => (isGatewayStatus(res.status) ? caches.match(UPDATING_URL).then((r) => r || res) : res),
      () => caches.match(OFFLINE_URL).then((r) => r || Response.error()),
    ),
  )
})
