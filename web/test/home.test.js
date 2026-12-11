import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { randomlyShown } from '../src/lib/home.js';

describe('randomlyShown', () => {
  it('names the parts the server picked at random, in the order shown', () => {
    const home = {
      picks: [{ id: 'beach' }, { id: 'garden' }],
      unwatched: { total: 9, items: [{ id: 'snow' }] },
      events: [{ id: 'trip-2019' }, { id: 'christmas-2020' }],
      added: [{ id: 'new' }],
    };
    assert.deepEqual(randomlyShown(home), { picks: ['beach', 'garden'], unwatched: ['snow'], events: ['trip-2019', 'christmas-2020'] });
  });
});
