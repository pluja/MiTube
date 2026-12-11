import { enterPage, leavePage } from './pageMemory.js';

export const route = $state({ path: location.pathname, search: location.search });

export function query() {
  return new URLSearchParams(route.search);
}

export function navigate(url, { replace = false } = {}) {
  const u = new URL(url, location.href);
  if (u.pathname + u.search === location.pathname + location.search) return;
  leavePage();
  history[replace ? 'replaceState' : 'pushState']({}, '', u);
  sync(false);
  if (!replace) scrollTo(0, 0);
}

function sync(byHistory) {
  route.path = location.pathname;
  route.search = location.search;
  enterPage(byHistory);
}

addEventListener('popstate', () => {
  leavePage();
  sync(true);
});

// Plain <a href="/..."> anywhere in the app becomes a client-side navigation.
addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin) return;
  if (a.pathname.startsWith('/media/') || a.pathname.startsWith('/api/')) return;
  e.preventDefault();
  navigate(a.href);
});

export { watchUrl, watchAtUrl, playlistUrl, personUrl, editUrl, eventUrl, faceUrl, faceKey, filterUrl, tasksUrl } from './urls.js';

export function setTitle(title) {
  document.title = title ? `${title} - MiTube` : 'MiTube';
}
