import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { insertAt, moveTo } from '../src/lib/order.js';

const list = ['a', 'b', 'c', 'd'];

describe('moveTo', () => {
  it('moves up and down by one', () => {
    assert.deepEqual(moveTo(list, 2, 1), ['a', 'c', 'b', 'd']);
    assert.deepEqual(moveTo(list, 1, 2), ['a', 'c', 'b', 'd']);
  });

  it('moves to the top and the bottom', () => {
    assert.deepEqual(moveTo(list, 2, 0), ['c', 'a', 'b', 'd']);
    assert.deepEqual(moveTo(list, 1, list.length - 1), ['a', 'c', 'd', 'b']);
  });

  it('stays within the list, and leaves it as it was', () => {
    assert.deepEqual(moveTo(list, 0, -1), list);
    assert.deepEqual(moveTo(list, 3, 9), list);
    assert.deepEqual(list, ['a', 'b', 'c', 'd']);
  });

  it('builds on the last move', () => {
    assert.deepEqual(moveTo(moveTo(list, 3, 2), 2, 1), ['a', 'd', 'b', 'c']);
  });
});

describe('insertAt', () => {
  it('puts an item back where it was', () => {
    assert.deepEqual(insertAt(['a', 'c'], 'b', 1), ['a', 'b', 'c']);
  });

  it('puts it last when the list got shorter', () => {
    assert.deepEqual(insertAt(['a'], 'd', 3), ['a', 'd']);
  });
});
