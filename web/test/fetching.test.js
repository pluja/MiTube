import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { appendUnseen, oneAtATime } from '../src/lib/fetching.js';

describe('appendUnseen', () => {
  it('adds the next page without what is shown already', () => {
    const shown = [{ id: 'a' }, { id: 'b' }];
    assert.deepEqual(appendUnseen(shown, [{ id: 'b' }, { id: 'c' }, { id: 'c' }]), [{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
    assert.deepEqual(appendUnseen(shown, []), shown);
    assert.deepEqual(appendUnseen([], [{ id: 'a' }]), [{ id: 'a' }]);
  });
});

describe('oneAtATime', () => {
  const later = () => {
    let settle;
    const promise = new Promise((resolve) => (settle = resolve));
    return { promise, settle };
  };

  it('runs once more after a burst of calls, never two at once', async () => {
    const asked = [];
    let running = 0;
    const answers = [later(), later()];
    const load = oneAtATime(async () => {
      running++;
      assert.equal(running, 1);
      asked.push(asked.length);
      await answers[asked.length - 1].promise;
      running--;
    });
    const first = load();
    const second = load();
    load();
    assert.deepEqual(asked, [0]);
    answers[0].settle();
    answers[1].settle();
    await second; // done once the run it asked for is
    assert.deepEqual(asked, [0, 1]);
    await first;
    answers.push(later());
    answers[2].settle();
    await load();
    assert.deepEqual(asked, [0, 1, 2]);
  });

  it('goes on after a load fails', async () => {
    let calls = 0;
    const load = oneAtATime(async () => {
      calls++;
      if (calls === 1) throw new Error('offline');
    });
    await assert.rejects(load(), /offline/);
    await load();
    assert.equal(calls, 2);
  });
});
