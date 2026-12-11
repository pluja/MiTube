import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { editUrl, eventUrl, faceKey, faceUrl, filterUrl, personUrl, playlistUrl, tasksUrl, watchAtUrl, watchUrl } from '../src/lib/urls.js';

describe('page URLs', () => {
  it('escape what they are given', () => {
    assert.equal(watchUrl('2026-08-02_beach day'), '/watch/2026-08-02_beach%20day');
    assert.equal(editUrl('a/b?c'), '/edit/a%2Fb%3Fc');
    assert.equal(playlistUrl('p#1'), '/playlist/p%231');
    assert.equal(personUrl('Zoë & Ana'), '/person/Zo%C3%AB%20%26%20Ana');
    assert.equal(eventUrl('2026-08 Crete'), '/event/2026-08%20Crete');
  });

  it('watchUrl can play on through a playlist or an event', () => {
    assert.equal(watchUrl('v1', { list: 'summer & sea' }), '/watch/v1?list=summer%20%26%20sea');
    assert.equal(watchUrl('v1', { event: 'christmas-2009' }), '/watch/v1?event=christmas-2009');
    assert.equal(watchUrl('v1', { list: '' }), '/watch/v1');
    assert.equal(watchUrl('v1', { list: null, event: null }), '/watch/v1');
  });

  it('watchAtUrl starts at a whole second', () => {
    assert.equal(watchAtUrl('v1', 65.9), '/watch/v1?t=65');
  });

  it('filterUrl searches for one value', () => {
    assert.equal(filterUrl('tag', 'summer & sea'), '/results?tag=summer%20%26%20sea');
    assert.equal(filterUrl('year', 1990), '/results?year=1990');
  });

  it('tasksUrl can open one task\'s form', () => {
    assert.equal(tasksUrl(), '/tasks');
    assert.equal(tasksUrl('subtitles.make'), '/tasks?start=subtitles.make');
  });
});

describe('faces', () => {
  const face = { video: '2026-08-02_beach day', n: 3, scan: '9f2c41d07ab3e815' };

  it('faceUrl is the picture of one face found in a video, by its scan', () => {
    assert.equal(faceUrl(face), '/media/faces/2026-08-02_beach%20day/3?scan=9f2c41d07ab3e815');
    assert.equal(faceUrl({ ...face, scan: '' }), '/media/faces/2026-08-02_beach%20day/3?scan=');
  });

  it('faceKey tells faces apart across videos and scans', () => {
    assert.equal(faceKey(face), '2026-08-02_beach day/9f2c41d07ab3e815/3');
    assert.notEqual(faceKey(face), faceKey({ ...face, scan: '04be7a1c55d2f9e0' }));
  });
});
