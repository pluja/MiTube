import { beforeEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';

// pageMemory.js uses Svelte's lifecycle and the browser's window, which
// plain Node hasn't: stand-ins, with the pages' unmounting done by hand.
const svelteStandIn = 'data:text/javascript,export const onDestroy = (fn) => globalThis.unmounting.push(fn); export const tick = async () => {};';
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    specifier === 'svelte' ? { url: svelteStandIn, shortCircuit: true } : nextResolve(specifier, context),
});
globalThis.unmounting = [];
globalThis.history = {};
globalThis.location = { pathname: '/', search: '' };
globalThis.scrollY = 0;
globalThis.scrollTo = (x, y) => (globalThis.scrollY = y);
const { enterPage, forgetPages, keep, leavePage, recall } = await import('../src/lib/pageMemory.js');

// As the router and Svelte do: the page is left, the address changes, the
// old page unmounts. back: with Back or Forward.
async function go(address, { back = false } = {}) {
  leavePage();
  location.pathname = address;
  enterPage(back);
  for (const unmount of globalThis.unmounting.splice(0)) unmount();
  if (!back) scrollTo(0, 0);
  await Promise.resolve(); // the scroll is put back once the page is drawn
}

describe('pageMemory', () => {
  beforeEach(async () => {
    await go('/start');
    forgetPages();
  });

  it('shows a list page as it was left on Back, not on a new visit', async () => {
    await go('/liked');
    keep('grid', () => 'the liked videos');
    scrollTo(0, 900);
    await go('/watch/a');
    await go('/liked', { back: true });
    assert.equal(recall('grid'), 'the liked videos');
    assert.equal(scrollY, 900);
    await go('/liked');
    assert.equal(recall('grid'), undefined);
  });

  it('keeps a list page however many videos are watched from it', async () => {
    await go('/liked');
    keep('grid', () => 'the liked videos');
    for (let i = 0; i < 20; i++) await go(`/watch/${i}`);
    await go('/liked', { back: true });
    assert.equal(recall('grid'), 'the liked videos');
  });

  it("doesn't draw an older visit when the last one kept nothing", async () => {
    await go('/liked');
    keep('grid', () => 'the liked videos');
    await go('/watch/a');
    await go('/liked');
    keep('grid', () => undefined); // left while still loading
    await go('/watch/b');
    await go('/liked', { back: true });
    assert.equal(recall('grid'), undefined);
  });

  it("forgets every page for whoever signs in next, the one being left too", async () => {
    await go('/liked');
    keep('grid', () => 'the liked videos');
    await go('/results');
    keep('grid', () => 'what was searched');
    forgetPages(); // signing out, then off to the start page
    await go('/');
    await go('/results', { back: true });
    assert.equal(recall('grid'), undefined);
    await go('/liked', { back: true });
    assert.equal(recall('grid'), undefined);
  });
});
