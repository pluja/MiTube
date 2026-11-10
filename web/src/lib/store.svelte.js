import { api } from './api.js';
import { isAdmin } from './session.svelte.js';

// Library-wide data shared by the sidebar, chips, forms and styleguide.
export const store = $state({ facets: { years: [], tags: [], people: [] }, playlists: [], people: [], inbox: 0, version: 0 });

export async function loadLibraryInfo() {
  const [facets, playlists, people, inbox] = await Promise.allSettled(
    [api.facets(), api.playlists(), api.people(), isAdmin() ? api.inbox({ limit: 0 }) : null]);
  if (facets.status === 'fulfilled') {
    const wasLoading = store.facets.loading;
    store.facets = facets.value;
    // Right after the server starts, the library may still be scanning.
    if (store.facets.loading) setTimeout(loadLibraryInfo, 1500);
    else if (wasLoading) store.version++;
  }
  if (playlists.status === 'fulfilled') store.playlists = playlists.value;
  if (people.status === 'fulfilled') store.people = people.value;
  if (inbox.value) store.inbox = inbox.value.total + inbox.value.loose.length;
}

/** Call after anything that changes the library; open pages re-fetch. */
export function libraryChanged() {
  loadLibraryInfo();
  store.version++;
}

export async function rescan() {
  await api.rescan();
  libraryChanged();
}
