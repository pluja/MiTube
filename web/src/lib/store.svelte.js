import { api } from './api.js';

// Library-wide data shared by the sidebar, chips and styleguide.
export const store = $state({ facets: { years: [], tags: [], people: [] }, version: 0 });

export async function loadFacets() {
  try { store.facets = await api.facets(); } catch {}
}

/** Call after anything that changes the library; open pages re-fetch. */
export function libraryChanged() {
  loadFacets();
  store.version++;
}

export async function rescan() {
  await api.rescan();
  libraryChanged();
}
