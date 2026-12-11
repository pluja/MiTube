// Pages as they were left, by address, so Back and Forward show one again at
// once and scrolled where it was; it then fetches what changed meanwhile.
import { onDestroy, tick } from 'svelte';
import { recentMap } from './recent.js';

// The browser would restore the scroll before the page is drawn.
history.scrollRestoration = 'manual';

const left = recentMap(8); // address → { scrollY, parts: { name: what it showed } }
const keepers = new Map(); // name → snapshot(), for the page on screen
let address = here();
let returning = false; // the page on screen was opened with Back or Forward
let stopRestoring = () => {};

function here() {
  return location.pathname + location.search;
}

/**
 * Keeps what snapshot() answers when the page is left, under `name`
 * (undefined: nothing). Call it while a component starts.
 */
export function keep(name, snapshot) {
  keepers.set(name, snapshot);
  onDestroy(() => {
    if (keepers.get(name) === snapshot) keepers.delete(name);
  });
}

/** What was kept under `name` when this page was left, if it's back with Back or Forward. */
export function recall(name) {
  return returning ? left.get(address)?.parts[name] : undefined;
}

/** For the router, before the address changes. */
export function leavePage() {
  stopRestoring();
  const parts = {};
  for (const [name, snapshot] of keepers) {
    const value = snapshot();
    if (value != null) parts[name] = value;
  }
  left.set(address, { scrollY, parts });
}

/**
 * Forgets every page kept, and what the page on screen would keep when it's
 * left: it's someone else's who signs in next on this device.
 */
export function forgetPages() {
  left.clear();
  keepers.clear();
  returning = false;
}

/** For the router, once the address changed; byHistory: with Back or Forward. */
export function enterPage(byHistory) {
  address = here();
  returning = byHistory;
  if (!byHistory) return;
  const y = left.get(address)?.scrollY ?? 0;
  tick().then(() => restoreScroll(y));
}

const userInput = ['wheel', 'touchstart', 'keydown', 'pointerdown'];

// A page that wasn't kept is still fetching what it shows: until it's tall
// enough, scroll again each time it grows, for a moment, unless the user
// scrolls first.
function restoreScroll(y) {
  scrollTo(0, y);
  if (scrollY >= y - 1) return;
  const growing = new ResizeObserver(() => {
    scrollTo(0, y);
    if (scrollY >= y - 1) stop();
  });
  const giveUp = setTimeout(stop, 3000);
  function stop() {
    growing.disconnect();
    clearTimeout(giveUp);
    for (const type of userInput) removeEventListener(type, stop, true);
    stopRestoring = () => {};
  }
  growing.observe(document.body);
  for (const type of userInput) addEventListener(type, stop, { capture: true, passive: true });
  stopRestoring = stop;
}
