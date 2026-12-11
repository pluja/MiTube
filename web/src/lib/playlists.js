// The server replaces the whole playlist on every save, so each edit sends
// all of it.
import { api } from './api.js';
import { libraryChanged } from './store.svelte.js';

async function save(p, changes) {
  const r = await api.updatePlaylist(p.id, {
    title: p.title, description: p.description ?? '', visibility: p.visibility, videos: p.videos, ...changes,
  });
  libraryChanged();
  return r;
}

export const addVideo = (p, id) => save(p, { videos: [...p.videos, id] });
export const removeVideo = (p, id) => save(p, { videos: p.videos.filter((v) => v !== id) });
/** The playlist as it is now: name, description, who sees it, videos in order. */
export const savePlaylist = (p) => save(p, {});

export async function create(fields, videos = []) {
  const r = await api.createPlaylist({ ...fields, videos });
  libraryChanged();
  return r;
}

export const visibilityLabel = (p) => (p.visibility === 'private' ? 'Private' : 'Family');
