import { api } from './api.js';
import { clearProgress, syncProgress } from './progress.svelte.js';
import { closePlayer } from './player.svelte.js';
import { navigate } from './router.svelte.js';
import { clearOffline } from './offline.svelte.js';
import { load, store } from './storage.js';

// features: optional services the server has set up ({ subtitles, subtitlesHost })
export const session = $state({ user: null, needsSetup: false, loaded: false, offline: false, features: {} });

// The last signed-in person, so saved videos can be watched without a
// network. The server stays in charge: any real answer replaces it.
const remember = (user) => store('user', user);

export const isAdmin = () => session.user?.role === 'admin';
/** Admins download anything; family members only what an admin allowed. */
export const canDownload = (video) => isAdmin() || !!video?.downloadable;

export async function loadSession() {
  try {
    const r = await api.me();
    session.user = r.user;
    session.needsSetup = r.needsSetup;
    session.features = r.features ?? {};
    remember(r.user);
  } catch (e) {
    // No answer at all (not an HTTP error): we're offline.
    if (e instanceof TypeError) {
      session.user = load('user');
      session.offline = true;
    }
  }
  session.loaded = true;
  if (session.user) syncProgress();
}

export function signedIn(user) {
  session.user = user;
  remember(user);
  session.needsSetup = false;
  syncProgress();
}

export async function logout() {
  try { await api.logout(); } catch {}
  closePlayer();
  clearProgress();
  await clearOffline();
  try { for (const k of await caches.keys()) await caches.delete(k); } catch {}
  session.user = null;
  remember(null);
  navigate('/', { replace: true });
}
