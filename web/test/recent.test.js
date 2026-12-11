import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { recentMap } from '../src/lib/recent.js';

describe('recentMap', () => {
  it('keeps the last few set, forgetting the oldest first', () => {
    const recent = recentMap(2);
    recent.set('/a', 1);
    recent.set('/b', 2);
    recent.set('/a', 3); // set again: now the newest
    recent.set('/c', 4);
    assert.equal(recent.get('/a'), 3);
    assert.equal(recent.get('/b'), undefined);
    assert.equal(recent.get('/c'), 4);
  });

  it('forgets one entry, or everything when cleared', () => {
    const recent = recentMap(2);
    recent.set('/a', 1);
    recent.set('/b', 2);
    recent.delete('/a');
    assert.equal(recent.get('/a'), undefined);
    assert.equal(recent.get('/b'), 2);
    recent.clear();
    assert.equal(recent.get('/b'), undefined);
  });
});
