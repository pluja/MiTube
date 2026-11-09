// Playlist edits. The server stores the whole order, so every change sends
// the full playlist, then refreshes the sidebar and menus.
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
/** Title, description and visibility, as edited in PlaylistDialog. */
export const describe = (p, fields) => save(p, fields);

/** Move the video at index i by delta (-1 up, +1 down). */
export function move(p, i, delta) {
  const v = [...p.videos];
  const j = i + delta;
  if (j < 0 || j >= v.length) return;
  [v[i], v[j]] = [v[j], v[i]];
  return save(p, { videos: v });
}

export async function create(fields, videos = []) {
  const r = await api.createPlaylist({ ...fields, videos });
  libraryChanged();
  return r;
}

export const visibilityLabel = (p) => (p.visibility === 'private' ? 'Private' : 'Family');
