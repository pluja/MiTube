import { api } from './api.js';

export const store = $state({ facets: { years: [], tags: [], people: [] }, playlists: [], people: [], version: 0 });

export async function loadLibraryInfo() {
  const [facets, playlists, people] = await Promise.allSettled([api.facets(), api.playlists(), api.people()]);
  if (facets.status === 'fulfilled') {
    // Right after the server starts, the library may still be scanning:
    // the live stream says when it's done.
    const wasLoading = store.facets.loading;
    store.facets = facets.value;
    if (wasLoading && !store.facets.loading) store.version++;
  }
  if (playlists.status === 'fulfilled') store.playlists = playlists.value;
  if (people.status === 'fulfilled') store.people = people.value;
}

/** Open pages re-fetch when `version` changes. */
export function libraryChanged() {
  loadLibraryInfo();
  store.version++;
}

export async function rescan() {
  await api.rescan();
  libraryChanged();
}
