export const watchUrl = (id, list) => `/watch/${encodeURIComponent(id)}${list ? `?list=${encodeURIComponent(list)}` : ''}`;
export const watchAtUrl = (id, seconds) => `/watch/${encodeURIComponent(id)}?t=${Math.floor(seconds)}`;
export const playlistUrl = (id) => `/playlist/${encodeURIComponent(id)}`;
export const personUrl = (name) => `/person/${encodeURIComponent(name)}`;
export const editUrl = (id) => `/edit/${encodeURIComponent(id)}`;
export const eventUrl = (id) => `/event/${encodeURIComponent(id)}`;
export const faceUrl = (f) => `/media/faces/${encodeURIComponent(f.video)}/${f.n}`;
export const faceKey = (f) => `${f.video}/${f.n}`;
export const filterUrl = (key, value) => `/results?${key}=${encodeURIComponent(value)}`;
