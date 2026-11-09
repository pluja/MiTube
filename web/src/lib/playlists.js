// Playlist edits (admin). The server stores the whole order, so every
// change sends the full list, then refreshes the sidebar/menus.
import { api } from './api.js';
import { libraryChanged } from './store.svelte.js';

async function save(p, videos) {
  const r = await api.updatePlaylist(p.id, { title: p.title, description: p.description ?? '', videos });
  libraryChanged();
  return r;
}

export const addVideo = (p, id) => save(p, [...p.videos, id]);
export const removeVideo = (p, id) => save(p, p.videos.filter((v) => v !== id));
export const rename = (p, title, description) => save({ ...p, title, description }, p.videos);

/** Move the video at index i by delta (-1 up, +1 down). */
export function move(p, i, delta) {
  const v = [...p.videos];
  const j = i + delta;
  if (j < 0 || j >= v.length) return;
  [v[i], v[j]] = [v[j], v[i]];
  return save(p, v);
}

export async function create(title, description, videos = []) {
  const r = await api.createPlaylist({ title, description, videos });
  libraryChanged();
  return r;
}
