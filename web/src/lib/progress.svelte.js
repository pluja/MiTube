// "Continue watching" positions. Saved on the server per person (so you can
// switch devices) and mirrored in localStorage so thumbnails render instantly.
import { api } from './api.js';
import { load, store } from './storage.js';

const cache = $state(load('progress', {}));
const lastSent = {};
const persist = () => store('progress', cache);

export function getProgress(id) {
  return cache[id] ?? 0;
}

/** Record a position. Pass sync=true to push to the server immediately. */
export function setProgress(id, time, duration, sync = false) {
  // Near the start or end counts as "not started" / "finished".
  if (!duration || time < 5 || time > duration - 5) delete cache[id];
  else cache[id] = Math.round(time);
  persist();
  const now = Date.now();
  if (sync || !lastSent[id] || now - lastSent[id] > 15000) {
    lastSent[id] = now;
    api.saveProgress(id, time, duration || 0).catch(() => {});
  }
}

export async function syncProgress() {
  try {
    const all = await api.progress();
    for (const k of Object.keys(cache)) delete cache[k];
    for (const [id, e] of Object.entries(all)) cache[id] = Math.round(e.t);
    persist();
  } catch {}
}

export function clearProgress() {
  for (const k of Object.keys(cache)) delete cache[k];
  store('progress', null);
}
