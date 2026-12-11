// What the watch page plays on through: a playlist, or an event.
import { api } from './api.js';
import { fetchFirst } from './fetching.js';

const MOST = 200; // the most videos the server sends at once

/**
 * { title, videos } of the queue watchUrl names: { list } a playlist, in
 * its order, or { event } an event, oldest first as its page shows it.
 */
export async function loadQueue({ list, event }) {
  if (list) {
    const { playlist, items } = await api.playlist(list);
    return { title: playlist.title, videos: items };
  }
  const pages = (offset, limit) => api.videos({ event, order: 'oldest', offset, limit });
  const [{ title }, { items }] = await Promise.all([api.event(event), fetchFirst(Infinity, MOST, pages)]);
  return { title, videos: items };
}
