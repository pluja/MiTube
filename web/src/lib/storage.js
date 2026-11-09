// Per-device JSON settings in localStorage. Never throws: private browsing
// or full storage just means nothing is remembered.
const PREFIX = 'mitube.';

export function load(key, fallback = null) {
  let raw = null;
  try { raw = localStorage.getItem(PREFIX + key); } catch { return fallback; }
  try { return JSON.parse(raw) ?? fallback; } catch { return raw ?? fallback; } // older plain strings
}

/** Saves value as JSON; null/undefined removes the key. */
export function store(key, value) {
  try {
    if (value == null) localStorage.removeItem(PREFIX + key);
    else localStorage.setItem(PREFIX + key, JSON.stringify(value));
  } catch {}
}
