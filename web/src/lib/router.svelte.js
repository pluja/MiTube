export const route = $state({ path: location.pathname, search: location.search });

export function query() {
  return new URLSearchParams(route.search);
}

export function navigate(url, { replace = false } = {}) {
  const u = new URL(url, location.href);
  if (u.pathname + u.search === location.pathname + location.search) return;
  history[replace ? 'replaceState' : 'pushState']({}, '', u);
  sync();
  if (!replace) scrollTo(0, 0);
}

function sync() {
  route.path = location.pathname;
  route.search = location.search;
}

addEventListener('popstate', sync);

// Plain <a href="/..."> anywhere in the app becomes a client-side navigation.
addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
  if (a.pathname.startsWith('/media/') || a.pathname.startsWith('/api/')) return;
  e.preventDefault();
  navigate(a.href);
});

export const watchUrl = (id, list) => `/watch/${encodeURIComponent(id)}${list ? `?list=${encodeURIComponent(list)}` : ''}`;
export const watchAtUrl = (id, seconds) => `/watch/${encodeURIComponent(id)}?t=${Math.floor(seconds)}`;
export const playlistUrl = (id) => `/playlist/${encodeURIComponent(id)}`;
export const personUrl = (name) => `/person/${encodeURIComponent(name)}`;
export const editUrl = (id) => `/edit/${encodeURIComponent(id)}`;
export const eventUrl = (id) => `/event/${encodeURIComponent(id)}`;
export const faceUrl = (f) => `/media/faces/${encodeURIComponent(f.video)}/${f.n}`;
export const faceKey = (f) => `${f.video}/${f.n}`;
export const filterUrl = (key, value) => `/results?${key}=${encodeURIComponent(value)}`;

export function setTitle(title) {
  document.title = title ? `${title} - MiTube` : 'MiTube';
}
