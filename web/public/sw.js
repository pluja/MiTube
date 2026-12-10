// MiTube service worker: makes the app installable, quick to open, and able
// to play videos saved for offline viewing.
//   app shell & API      → network first, cached copy when offline
//   hashed assets, thumbs → cache first (their URLs change when content does)
//   videos saved offline → served from the offline cache, seeking included
//   other videos, sign-in, guest and admin calls, live events → straight to the network
const CACHE = 'mitube-v3';
const OFFLINE = 'mitube-offline'; // keep in sync with src/lib/offline.svelte.js
const SHELL = ['/', '/theme.js', '/manifest.webmanifest', '/icon.svg'];

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE && k !== OFFLINE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== location.origin) return;
  // Never cache anything personal or security-related, nor the live event
  // stream: it never ends.
  if (/^\/api\/(auth|guest|admin)\//.test(url.pathname) || url.pathname === '/api/live') return;

  if (req.mode === 'navigate') {
    e.respondWith(networkFirst(req, '/'));
  } else if (/^\/media\/[^/]+\/video$/.test(url.pathname)) {
    e.respondWith(savedVideo(req).then((res) => res ?? fetch(req)));
  } else if (url.pathname.startsWith('/assets/') || url.pathname.endsWith('/thumb')) {
    e.respondWith(cacheFirst(req));
  } else if (url.pathname.startsWith('/api/')) {
    e.respondWith(networkFirst(req));
  }
});

// A saved video, answering the player's Range requests from the cached file.
async function savedVideo(req) {
  const cache = await caches.open(OFFLINE);
  const hit = await cache.match(req, { ignoreSearch: true });
  if (!hit) return null;
  const range = /bytes=(\d+)-(\d*)/.exec(req.headers.get('Range') ?? '');
  if (!range) return hit;
  const blob = await hit.blob();
  const start = +range[1];
  const end = range[2] ? Math.min(+range[2], blob.size - 1) : blob.size - 1;
  return new Response(blob.slice(start, end + 1), {
    status: 206,
    headers: {
      'Content-Type': hit.headers.get('Content-Type') ?? 'video/mp4',
      'Content-Range': `bytes ${start}-${end}/${blob.size}`,
      'Content-Length': String(end - start + 1),
      'Accept-Ranges': 'bytes',
    },
  });
}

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
  const hit = await caches.match(req); // any cache, including saved thumbnails
  if (hit) return hit;
  const res = await fetch(req);
  if (res.ok) (await caches.open(CACHE)).put(req, res.clone());
  return res;
}
