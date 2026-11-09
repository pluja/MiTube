// MiTube service worker: makes the app installable and quick to open.
//   app shell & API  → network first, cached copy when offline
//   hashed assets & thumbnails → cache first (their URLs change when content does)
//   video streams, sign-in, guest and admin calls → never cached
const CACHE = 'mitube-v2';

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.add('/')).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== location.origin) return;
  if (url.pathname.endsWith('/video')) return;
  // Never cache anything personal or security-related.
  if (/^\/api\/(auth|guest|admin)\//.test(url.pathname)) return;

  if (req.mode === 'navigate') {
    e.respondWith(networkFirst(req, '/'));
  } else if (url.pathname.startsWith('/assets/') || url.pathname.endsWith('/thumb')) {
    e.respondWith(cacheFirst(req));
  } else if (url.pathname.startsWith('/api/')) {
    e.respondWith(networkFirst(req));
  }
});

async function networkFirst(req, fallbackKey) {
  const cache = await caches.open(CACHE);
  try {
    const res = await fetch(req);
    if (res.ok) cache.put(fallbackKey ?? req, res.clone());
    return res;
  } catch (err) {
    const hit = await cache.match(fallbackKey ?? req);
    if (hit) return hit;
    throw err;
  }
}

async function cacheFirst(req) {
  const cache = await caches.open(CACHE);
  const hit = await cache.match(req);
  if (hit) return hit;
  const res = await fetch(req);
  if (res.ok) cache.put(req, res.clone());
  return res;
}
