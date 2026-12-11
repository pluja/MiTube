import { enterPage, leavePage } from './pageMemory.js';

export const route = $state({ path: location.pathname, search: location.search });

export function query() {
  return new URLSearchParams(route.search);
}

let leaveGuard = null;

/**
 * For a page with unsaved work: ask() answers, maybe later, whether to
 * leave it anyway. Links, Back and navigate() ask while it's set. Returns
 * the function that stops asking, so it can be an $effect's return value.
 */
export function askBeforeLeaving(ask) {
  leaveGuard = ask;
  return () => {
    if (leaveGuard === ask) leaveGuard = null;
  };
}

export async function navigate(url, { replace = false } = {}) {
  const u = new URL(url, location.href);
  if (u.pathname + u.search === location.pathname + location.search) return;
  if (leaveGuard && !(await leaveGuard())) return;
  const isSamePage = u.pathname === location.pathname; // e.g. another ?order=, which keeps its place
  leavePage();
  history[replace ? 'replaceState' : 'pushState']({}, '', u);
  sync(false);
  if (!replace || !isSamePage) scrollTo(0, 0);
}

function sync(byHistory) {
  route.path = location.pathname;
  route.search = location.search;
  enterPage(byHistory);
}

// Back and Forward have changed the address already: it's put back while
// the page asks, and gone back again if leaving is fine.
let leavingAnyway = false;
async function onPopState() {
  if (!leaveGuard || leavingAnyway) {
    leavingAnyway = false;
    leavePage();
    sync(true);
    return;
  }
  history.pushState({}, '', route.path + route.search);
  if (!(await leaveGuard())) return;
  leavingAnyway = true;
  history.back();
}

addEventListener('popstate', onPopState);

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
