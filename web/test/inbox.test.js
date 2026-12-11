import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { decidedText } from '../src/lib/inbox.js';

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
