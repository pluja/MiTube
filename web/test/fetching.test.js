import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { appendUnseen } from '../src/lib/fetching.js';

describe('appendUnseen', () => {
  it('adds the next page without what is shown already', () => {
    const shown = [{ id: 'a' }, { id: 'b' }];
    assert.deepEqual(appendUnseen(shown, [{ id: 'b' }, { id: 'c' }, { id: 'c' }]), [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
    assert.deepEqual(appendUnseen(shown, []), shown);
    assert.deepEqual(appendUnseen([], [{ id: 'a' }]), [{ id: 'a' }]);
  });
});
