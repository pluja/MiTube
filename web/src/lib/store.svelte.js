import { api } from './api.js';

// Library-wide data shared by the sidebar, chips, forms and styleguide.
export const store = $state({ facets: { years: [], tags: [], people: [] }, playlists: [], people: [], version: 0 });

export async function loadLibraryInfo() {
  const [facets, playlists, people] = await Promise.allSettled([api.facets(), api.playlists(), api.people()]);
  if (facets.status === 'fulfilled') store.facets = facets.value;
  if (playlists.status === 'fulfilled') store.playlists = playlists.value;
  if (people.status === 'fulfilled') store.people = people.value;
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
