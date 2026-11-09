import { api } from './api.js';
import { clearProgress, syncProgress } from './progress.svelte.js';
import { closePlayer } from './player.svelte.js';
import { navigate } from './router.svelte.js';

export const session = $state({ user: null, needsSetup: false, loaded: false });

export const isAdmin = () => session.user?.role === 'admin';

export async function loadSession() {
  try {
    const r = await api.me();
    session.user = r.user;
    session.needsSetup = r.needsSetup;
  } catch {}
  session.loaded = true;
  if (session.user) syncProgress();
}

export function signedIn(user) {
  session.user = user;
  session.needsSetup = false;
  syncProgress();
}

export async function logout() {
  try { await api.logout(); } catch {}
  closePlayer();
  clearProgress();
  try { for (const k of await caches.keys()) await caches.delete(k); } catch {}
  session.user = null;
  navigate('/', { replace: true });
}
