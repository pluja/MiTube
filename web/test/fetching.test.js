import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { appendUnseen, backgroundSaves, fetchFirst, oneAtATime } from '../src/lib/fetching.js';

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

describe('fetchFirst', () => {
  const list = Array.from({ length: 10 }, (_, i) => ({ id: `v${i}` }));
  const pagesOf = (all) => {
    const asked = [];
    const fetchPage = async (offset, limit) => {
      asked.push([offset, limit]);
      return { items: all.slice(offset, offset + limit), total: all.length };
    };
    return { asked, fetchPage };
  };

  it('fetches as many as were shown, in pages no bigger than the server allows', async () => {
    const { asked, fetchPage } = pagesOf(list);
    const r = await fetchFirst(7, 3, fetchPage);
    assert.deepEqual(asked, [[0, 3], [3, 3], [6, 1]]);
    assert.deepEqual(r.items.map((v) => v.id), ['v0', 'v1', 'v2', 'v3', 'v4', 'v5', 'v6']);
    assert.equal(r.fetched, 7);
    assert.equal(r.total, 10);
  });

  it('stops where a shorter list ends', async () => {
    const { asked, fetchPage } = pagesOf(list.slice(0, 4));
    const r = await fetchFirst(9, 3, fetchPage);
    assert.deepEqual(asked, [[0, 3], [3, 3]]);
    assert.equal(r.fetched, 4);
    assert.equal(r.total, 4);
  });

  it('stops fetching once it is no longer wanted', async () => {
    const { asked, fetchPage } = pagesOf(list);
    let wanted = true;
    const r = await fetchFirst(9, 3, async (offset, limit) => {
      wanted = false; // say, other filters were chosen meanwhile
      return fetchPage(offset, limit);
    }, () => wanted);
    assert.deepEqual(asked, [[0, 3]]);
    assert.equal(r.fetched, 3);
  });

  it('shows a video once when the list moved between pages', async () => {
    const answers = [{ items: [{ id: 'a' }, { id: 'b' }], total: 4 }, { items: [{ id: 'b' }, { id: 'c' }], total: 4 }];
    const r = await fetchFirst(4, 2, async () => answers.shift());
    assert.deepEqual(r.items.map((v) => v.id), ['a', 'b', 'c']);
    assert.equal(r.fetched, 4);
  });
});

describe('backgroundSaves', () => {
  it('takes an answer when nothing changed meanwhile', async () => {
    const saves = backgroundSaves();
    const answer = await saves.fetching(async () => ({ title: 'Trip' }))();
    assert.deepEqual(saves.merge({ title: 'Old' }, answer), { title: 'Trip' });
  });

  it('keeps what is shown over an answer to a fetch sent before the latest change', async () => {
    let answer;
    const saves = backgroundSaves();
    const answering = saves.fetching(() => new Promise((resolve) => (answer = resolve)))();
    await saves.save(async () => {});
    answer({ order: 'before' });
    const shown = { order: 'after' };
    assert.equal(saves.merge(shown, await answering), shown);
  });

  it('keeps what is shown over an answer that comes while a change is being saved', async () => {
    let finishSave;
    const saves = backgroundSaves();
    const saving = saves.save(() => new Promise((resolve) => (finishSave = resolve)));
    assert.equal(saves.isSaving(), true);
    const answer = await saves.fetching(async () => ({ order: 'in between' }))();
    const shown = { order: 'latest' };
    assert.equal(saves.merge(shown, answer), shown);
    finishSave();
    await saving;
    assert.equal(saves.isSaving(), false);
  });

  it('passes on a failed save, then takes what the server kept', async () => {
    const saves = backgroundSaves();
    await assert.rejects(saves.save(async () => { throw new Error('offline'); }), /offline/);
    assert.equal(saves.isSaving(), false);
    const answer = await saves.fetching(async () => ({ order: 'as the server kept it' }))();
    assert.deepEqual(saves.merge({ order: 'unsaved' }, answer), { order: 'as the server kept it' });
  });
});
