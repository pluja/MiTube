import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { decidedText, inBatches } from '../src/lib/inbox.js';

describe('decidedText', () => {
  it('names one video', () => {
    assert.equal(decidedText('published', { title: 'Beach day' }), 'Published "Beach day"');
    assert.equal(decidedText('hidden', { title: 'Beach day' }), 'Hid "Beach day"');
    assert.equal(decidedText('', { title: 'Beach day' }), 'Put back "Beach day"');
  });

  it('counts many', () => {
    assert.equal(decidedText('published', { count: 12 }), 'Published 12 videos');
    assert.equal(decidedText('hidden', { count: 1 }), 'Hid 1 video');
  });
});

describe('inBatches', () => {
  it('sends a long list a few at a time, in order, one after another', async () => {
    const ids = Array.from({ length: 7 }, (_, i) => `video-${i}`);
    const sent = [];
    let sending = 0;
    await inBatches(ids, async (some) => {
      assert.equal(sending++, 0, 'one at a time');
      await Promise.resolve();
      sent.push(some);
      sending--;
    }, 3);
    assert.deepEqual(sent, [['video-0', 'video-1', 'video-2'], ['video-3', 'video-4', 'video-5'], ['video-6']]);
  });

  it('keeps each request under what the server reads (64 KiB) by default, even for the longest ids', async () => {
    // A source video's id: its source's and file's names, 60 letters each at most, in any script.
    const longest = (i) => `${'𠀀'.repeat(60)}_${'𠀀'.repeat(60)}_${`${i}`.padStart(6, '0')}`;
    const ids = Array.from({ length: 2000 }, (_, i) => longest(i));
    const sizes = [];
    await inBatches(ids, async (some) => sizes.push(Buffer.byteLength(JSON.stringify({ ids: some, decision: '' }))));
    assert.ok(sizes.length > 1);
    assert.ok(Math.max(...sizes) < 64 << 10, `${Math.max(...sizes)} bytes`);
  });

  it('stops at the first failure', async () => {
    const sent = [];
    const failing = inBatches(['a', 'b', 'c'], async (some) => {
      if (some[0] === 'b') throw new Error('offline');
      sent.push(some);
    }, 1);
    await assert.rejects(failing, /offline/);
    assert.deepEqual(sent, [['a']]);
  });

  it('sends nothing for no ids', async () => {
    let calls = 0;
    await inBatches([], async () => calls++);
    assert.equal(calls, 0);
  });
});
