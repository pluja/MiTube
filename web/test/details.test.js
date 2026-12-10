import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { keptText, mergeDetails } from '../src/lib/details.js';

const video = (fields) => ({
  title: '3 May 2020', description: '', date: '2020-05-03', tags: [], people: [], authors: [], downloadable: false, ...fields,
});

describe('mergeDetails', () => {
  it('follows the video where the form is untouched', () => {
    const before = video(), after = video({ title: 'Kites over the dunes', description: 'Two kites tangle.', tags: ['kite'] });
    assert.deepEqual(mergeDetails(video(), before, after), { details: after, kept: [] });
  });

  it('keeps what the person wrote, and says when the video changed under it', () => {
    const form = video({ title: 'Our kites', date: '2020-05-04' });
    const after = video({ title: 'Kites over the dunes', description: 'Two kites tangle.' });
    assert.deepEqual(mergeDetails(form, video(), after), {
      details: video({ title: 'Our kites', description: 'Two kites tangle.', date: '2020-05-04' }), kept: ['title'],
    });
  });

  it("doesn't warn when the video changed to what the person wrote", () => {
    const form = video({ title: 'Kites' });
    assert.deepEqual(mergeDetails(form, video(), video({ title: 'Kites' })).kept, []);
  });

  it('merges lists both changed', () => {
    const before = video({ people: ['Ana', 'Ben'] });
    const form = video({ people: ['Ana', 'Clara'] }); // took Ben off, added Clara
    const after = video({ people: ['Ana', 'Ben', 'Dani'] }); // a face was named Dani
    assert.deepEqual(mergeDetails(form, before, after), { details: video({ people: ['Ana', 'Clara', 'Dani'] }), kept: [] });
    assert.deepEqual(mergeDetails(before, before, video({ people: ['Dani', 'Ana'] })).details.people, ['Dani', 'Ana']);
  });
});

describe('keptText', () => {
  it('names the fields kept', () => {
    assert.equal(keptText([]), '');
    assert.equal(keptText(['title']), 'The title changed while you were editing. Saving keeps yours.');
    assert.equal(keptText(['title', 'downloadable']), 'The title and download setting changed while you were editing. Saving keeps yours.');
  });
});
