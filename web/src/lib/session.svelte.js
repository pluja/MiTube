import { api } from './api.js';
import { clearProgress, syncProgress } from './progress.svelte.js';
import { closePlayer } from './player.svelte.js';
import { navigate } from './router.svelte.js';
import { clearOffline } from './offline.svelte.js';
import { forgetPages } from './pageMemory.js';
import { load, store } from './storage.js';

// features: optional services the server has set up ({ subtitles, subtitlesHost })
export const session = $state({ user: null, needsSetup: false, loaded: false, offline: false, features: {} });

// The last signed-in person, so saved videos can be watched without a
// network. The server stays in charge: any real answer replaces it.
const remember = (user) => store('user', user);

export const isAdmin = () => session.user?.role === 'admin';
export const canDownload = (video) => isAdmin() || !!video?.downloadable;

export async function loadSession() {
  try {
    const r = await api.me();
    if (r.user) await claimDevice(r.user);
    session.user = r.user;
    session.needsSetup = r.needsSetup;
    session.features = r.features ?? {};
    remember(r.user);
  } catch (e) {
    // fetch rejects with TypeError only when there was no answer at all.
    if (e instanceof TypeError) {
      session.user = load('user');
      session.offline = true;
    }
  }
  session.loaded = true;
  if (session.user) syncProgress();
}

export async function signedIn(user) {
  await claimDevice(user);
  session.user = user;
  remember(user);
  session.needsSetup = false;
  syncProgress();
}

export async function logout() {
  try { await api.logout(); } catch {}
  await forgetDevice();
  session.user = null;
  remember(null);
  navigate('/', { replace: true });
}

// Saved videos, progress, cached pages and pages kept for Back belong to
// whoever signed in last. A session that simply expired never runs logout,
// so they are also wiped when someone else signs in on this device.
async function claimDevice(user) {
  if (load('owner') !== user.id) await forgetDevice();
  store('owner', user.id);
}

async function forgetDevice() {
  closePlayer();
  clearProgress();
  await clearOffline();
  try { for (const k of await caches.keys()) await caches.delete(k); } catch {}
  store('owner', null);
  forgetPages(); // last: logout leaves the page right after, with nothing kept of it
}
