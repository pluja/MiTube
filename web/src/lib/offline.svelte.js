// The service worker (public/sw.js) plays saved videos from Cache Storage,
// seeking included. Needs HTTPS (or localhost), like every service-worker feature.
import { videoSrc } from './api.js';
import { load, store } from './storage.js';

const CACHE = 'mitube-offline'; // keep in sync with public/sw.js

// Browsers only offer Cache Storage over HTTPS or on localhost.
const hasCaches = typeof caches !== 'undefined';
export const offlineSupported = hasCaches && 'serviceWorker' in navigator && isSecureContext;

/** By id: { video, size, saved } */
export const saved = $state(load('offline', {}));
/** By id: fraction done, 0..1 */
export const saving = $state({});

const persist = () => store('offline', saved);

// The cache key ignores ?web=…, matching how the service worker looks it up.
const key = (id) => new URL(videoSrc(id), location.href).pathname;

export async function saveOffline(video) {
  const id = video.id;
  saving[id] = 0;
  try {
    const res = await fetch(videoSrc(id, { web: video.web }));
    if (!res.ok) throw new Error(`Download failed (${res.status})`);
    const total = +res.headers.get('Content-Length') || video.size;
    const [toCache, toCount] = res.body.tee();
    const cache = await caches.open(CACHE);
    const stored = cache.put(key(id), new Response(toCache, {
      headers: { 'Content-Type': res.headers.get('Content-Type') || 'video/mp4', 'Content-Length': String(total) },
    }));
    let got = 0;
    for (const reader = toCount.getReader(); ;) {
      const { done, value } = await reader.read();
      if (done) break;
      got += value.length;
      saving[id] = got / total;
    }
    await stored;
    if (video.thumb) await cache.add(video.thumb).catch(() => {});
    warmAppShell();
    navigator.storage?.persist?.();
    saved[id] = { video: $state.snapshot(video), size: got, saved: new Date().toISOString() };
    persist();
  } finally {
    delete saving[id];
  }
}

// The service worker caches what it fetches, so the app can start offline
// even right after a first visit.
function warmAppShell() {
  for (const el of document.querySelectorAll('script[src], link[rel="stylesheet"]')) {
    fetch(el.src || el.href).catch(() => {});
  }
}

export async function removeOffline(id) {
  const cache = await caches.open(CACHE);
  await cache.delete(key(id));
  if (saved[id]?.video.thumb) await cache.delete(saved[id].video.thumb);
  delete saved[id];
  persist();
}

export async function clearOffline() {
  if (hasCaches) await caches.delete(CACHE).catch(() => {});
  for (const id of Object.keys(saved)) delete saved[id];
  store('offline', null);
}
