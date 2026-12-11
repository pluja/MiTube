import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { changeText, changedBy } from '../src/lib/history.js';
import { fullDate } from '../src/lib/format.js';

describe('changedBy', () => {
  it('names the person, the AI model or MiTube', () => {
    assert.equal(changedBy({ kind: 'person', account: 'u_1', name: 'Alex' }), 'Alex');
    assert.equal(changedBy({ kind: 'ai', model: 'qwen2.5vl:7b', runs: ['run_1'] }), 'AI · qwen2.5vl:7b');
    assert.equal(changedBy({ kind: 'mitube' }), 'MiTube');
  });

  it('names who accepted the AI\'s change, on review', () => {
    assert.equal(changedBy({ kind: 'ai', model: 'qwen2.5vl:7b', account: 'u_1', name: 'Alex' }), 'AI · qwen2.5vl:7b, accepted by Alex');
  });
});

describe('changeText', () => {
  it('shows a field going from one value to the other', () => {
    assert.equal(changeText({ field: 'title', old: { title: 'Snow', autoTitle: true }, new: { title: 'Snow day' } }), 'Title: “Snow” → “Snow day”');
    assert.equal(changeText({ field: 'downloadable', old: { downloadable: false }, new: { downloadable: true } }), 'Family can download: no → yes');
  });

  it('counts the lines of subtitles someone fixed', () => {
    const fix = { field: 'subtitles', old: { subtitles: 'video.en.vtt' }, new: { subtitles: 'video.edit1.en.vtt' } };
    assert.equal(changeText({ ...fix, lines: 3 }), 'Subtitles: 3 lines fixed by hand');
    assert.equal(changeText({ ...fix, lines: 1 }), 'Subtitles: 1 line fixed by hand');
  });

  it('says when a text was empty', () => {
    assert.equal(changeText({ field: 'description', old: { description: '' }, new: { description: 'Frost.' } }), 'Description: empty → “Frost.”');
  });

  it('shortens a long description to one line', () => {
    const text = changeText({ field: 'description', old: { description: '' }, new: { description: `Line one\n\n${'word '.repeat(40)}` } });
    assert.match(text, /^Description: empty → “Line one word word .*…”$/);
    assert.ok(text.length < 110, text);
  });

  it('says when a date was only the file\'s', () => {
    assert.equal(changeText({ field: 'date', old: { date: '2009-08-02', dateGuessed: true }, new: { date: '2009-08-02' } }),
      `Filmed on: ${fullDate('2009-08-02')} (only the file's date) → ${fullDate('2009-08-02')}`);
  });

  it('lists the names added to a list and taken off it', () => {
    assert.equal(changeText({ field: 'people', old: { people: ['Leo'] }, new: { people: ['Leo', 'Maya', 'Ana'] } }), 'People: added Maya, Ana');
    assert.equal(changeText({ field: 'tags', old: { tags: ['snow', 'hill'] }, new: { tags: ['hill', 'sledge'] } }), 'Tags: added sledge; removed snow');
    assert.equal(changeText({ field: 'authors', old: { authors: ['Dad', 'Mum'] }, new: { authors: ['Mum', 'Dad'] } }), 'Filmed by: Dad, Mum → Mum, Dad');
  });

  it('shows the details a video was added with', () => {
    assert.equal(changeText({ field: 'title', new: { title: 'Kite flying' } }), 'Title: “Kite flying” (when added)');
    assert.equal(changeText({ field: 'tags', new: { tags: ['park', 'kite'] } }), 'Tags: park, kite (when added)');
  });
});
