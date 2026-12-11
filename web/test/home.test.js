import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { keepShuffled } from '../src/lib/home.js';

const home = (tag) => ({
  picks: [{ id: `${tag}-pick` }],
  unwatched: { total: tag.length, items: [{ id: `${tag}-unwatched` }] },
  events: [{ id: `${tag}-event` }],
  added: [{ id: `${tag}-added` }],
  onThisDay: { items: [{ id: `${tag}-day` }], exact: true },
});

describe('keepShuffled', () => {
  it('keeps the random parts as shown and takes everything else fresh', () => {
    const shown = home('old');
    const fresh = home('newer');
    const merged = keepShuffled(shown, fresh);
    assert.equal(merged.picks, shown.picks);
    assert.equal(merged.unwatched.items, shown.unwatched.items);
    assert.equal(merged.events, shown.events);
    assert.equal(merged.unwatched.total, fresh.unwatched.total);
    assert.equal(merged.added, fresh.added);
    assert.equal(merged.onThisDay, fresh.onThisDay);
  });

  it('takes fresh random parts where there were none to show', () => {
    const shown = { ...home('old'), picks: [], events: [], unwatched: { total: 0, items: [] } };
    const fresh = home('newer');
    const merged = keepShuffled(shown, fresh);
    assert.equal(merged.picks, fresh.picks);
    assert.equal(merged.unwatched.items, fresh.unwatched.items);
    assert.equal(merged.events, fresh.events);
  });
});
