import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';

// queue.js asks the server through api.js, which reads the session, a
// Svelte module plain Node can't run: a stand-in answers instead.
const apiStandIn = 'data:text/javascript,export const api = globalThis.apiStandIn;';
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    specifier.endsWith('/api.js') ? { url: apiStandIn, shortCircuit: true } : nextResolve(specifier, context),
});
const asked = [];
globalThis.apiStandIn = {
  playlist: async (id) => ({ playlist: { id, title: 'Summer' }, items: [{ id: 'b' }, { id: 'a' }] }),
  event: async (id) => ({ id, title: 'Christmas 2009', count: 450 }),
  // An event's 450 videos, oldest first, at most 200 at a time.
  videos: async (params) => {
    asked.push(params);
    const all = Array.from({ length: 450 }, (_, i) => ({ id: `v${i}` }));
    return { items: all.slice(params.offset, params.offset + Math.min(params.limit, 200)), total: all.length };
  },
};
const { loadQueue } = await import('../src/lib/queue.js');

describe('loadQueue', () => {
  it('plays a playlist in its order', async () => {
    assert.deepEqual(await loadQueue({ list: 'p1' }), { title: 'Summer', videos: [{ id: 'b' }, { id: 'a' }] });
  });

  it('plays all of an event, oldest first', async () => {
    const queue = await loadQueue({ event: 'christmas-2009' });
    assert.equal(queue.title, 'Christmas 2009');
    assert.equal(queue.videos.length, 450);
    assert.equal(queue.videos[0].id, 'v0');
    assert.equal(queue.videos[449].id, 'v449');
    assert.ok(asked.every((p) => p.event === 'christmas-2009' && p.order === 'oldest'));
  });
});
