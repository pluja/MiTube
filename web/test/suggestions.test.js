import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { acceptedText, changedText, editsFor } from '../src/lib/suggestions.js';

describe('changedText', () => {
  it('says what someone changed since', () => {
    assert.equal(changedText([]), '');
    assert.equal(changedText(['title']), 'Someone changed its title since the AI suggested this.');
    assert.equal(changedText(['title', 'description']), 'Someone changed its title and description since the AI suggested this.');
  });
});

describe('editsFor', () => {
  const form = { title: 'Our kite', description: 'Windy.', tags: ['kite'] };

  it('sends only what the AI may change', () => {
    assert.deepEqual(editsFor({ title: 'Kites', description: '', tags: [] }, form), { title: 'Our kite', tags: ['kite'] });
    assert.deepEqual(editsFor({ title: '', description: 'Two kites.', tags: [] }, form), { description: 'Windy.', tags: ['kite'] });
  });
});

describe('acceptedText', () => {
  it('counts what was accepted, and what was left', () => {
    assert.equal(acceptedText({ accepted: 1, skipped: [] }), 'Accepted 1 suggestion.');
    assert.equal(acceptedText({ accepted: 8, skipped: [{}] }), 'Accepted 8 suggestions. 1 is left for you to check.');
    assert.equal(acceptedText({ accepted: 0, skipped: [{}, {}] }), 'Accepted 0 suggestions. 2 are left for you to check.');
  });
});
