/** With a queue to play on through: { list } a playlist's id, or { event } an event's. */
export function watchUrl(id, { list, event } = {}) {
  const queue = list ? `?list=${encodeURIComponent(list)}` : event ? `?event=${encodeURIComponent(event)}` : '';
  return `/watch/${encodeURIComponent(id)}${queue}`;
}
export const watchAtUrl = (id, seconds) => `/watch/${encodeURIComponent(id)}?t=${Math.floor(seconds)}`;
export const playlistUrl = (id) => `/playlist/${encodeURIComponent(id)}`;
export const personUrl = (name) => `/person/${encodeURIComponent(name)}`;
export const editUrl = (id) => `/edit/${encodeURIComponent(id)}`;
export const eventUrl = (id) => `/event/${encodeURIComponent(id)}`;
// A face is numbered by its video's latest scan: scan is that scan's stamp.
export const faceUrl = (f) => `/media/faces/${encodeURIComponent(f.video)}/${f.n}?scan=${encodeURIComponent(f.scan)}`;
export const faceKey = (f) => `${f.video}/${f.scan}/${f.n}`;
export const filterUrl = (key, value) => `/results?${key}=${encodeURIComponent(value)}`;
/** The Tasks page; with a kind, it opens that task's form. */
export const tasksUrl = (kind) => (kind ? `/tasks?start=${encodeURIComponent(kind)}` : '/tasks');
