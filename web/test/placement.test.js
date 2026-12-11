import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { dropdown, sheet } from '../src/lib/placement.js';

// A 1000 × 800 window, all of it visible, and a 300-wide field near the top.
const viewport = { width: 1000, height: 800 };
const visible = { top: 0, height: 800 };
const field = { top: 100, bottom: 144, left: 50, width: 300 };
const near = (top) => ({ ...field, top, bottom: top + 44 });

describe('dropdown', () => {
  it('opens under its anchor, lined up with it', () => {
    const at = dropdown({ anchor: field, viewport, visible, content: { width: 200, height: 120 } });
    assert.deepEqual(at, { downwards: true, left: 50, width: 300, maxHeight: 360, top: 148 });
  });

  it('opens above when it doesn’t fit below and does above', () => {
    const at = dropdown({ anchor: near(600), viewport, visible, content: { width: 200, height: 300 } });
    assert.equal(at.downwards, false);
    assert.equal(at.bottom, 204);
    assert.equal(at.maxHeight, 360);
  });

  it('takes the roomier side when it fits on neither', () => {
    const at = dropdown({ anchor: near(300), viewport: { width: 1000, height: 600 }, visible: { top: 0, height: 600 },
      content: { width: 200, height: 1000 } });
    assert.equal(at.downwards, false);
    assert.equal(at.maxHeight, 288);
  });

  it('keeps clear of a phone keyboard covering the bottom', () => {
    const at = dropdown({ anchor: near(300), viewport, visible: { top: 0, height: 400 }, content: { width: 200, height: 200 } });
    assert.equal(at.downwards, false);
  });

  it('stays on its side while the list fits there, though the other side has more room', () => {
    const before = dropdown({ anchor: near(400), viewport, visible, content: { width: 200, height: 300 } });
    assert.equal(before.downwards, true);
    const after = dropdown({ anchor: near(500), viewport, visible, content: { width: 200, height: 200 }, before });
    assert.equal(after.downwards, true);
  });

  it('moves to the other side once a growing list no longer fits', () => {
    const before = dropdown({ anchor: near(600), viewport, visible, content: { width: 200, height: 40 } });
    assert.equal(before.downwards, true);
    assert.equal(before.maxHeight, 144);
    const after = dropdown({ anchor: near(600), viewport, visible, content: { width: 200, height: 300 }, before });
    assert.equal(after.downwards, false);
    assert.equal(after.maxHeight, 360);
  });

  it('grows wider for longer options, up to a limit, and never narrower while open', () => {
    const narrow = { ...field, width: 100 };
    const first = dropdown({ anchor: narrow, viewport, visible, content: { width: 250, height: 100 } });
    assert.equal(first.width, 250);
    const filtered = dropdown({ anchor: narrow, viewport, visible, content: { width: 120, height: 100 }, before: first });
    assert.equal(filtered.width, 250);
    const long = dropdown({ anchor: narrow, viewport, visible, content: { width: 900, height: 100 }, before: first });
    assert.equal(long.width, 400);
  });

  it('stays inside the window’s sides', () => {
    const right = dropdown({ anchor: { ...field, left: 900, width: 80 }, viewport, visible, content: { width: 300, height: 100 } });
    assert.equal(right.left, 1000 - 8 - 300);
    const small = dropdown({ anchor: { ...field, left: 0, width: 80 }, viewport: { width: 320, height: 800 }, visible,
      content: { width: 600, height: 100 } });
    assert.deepEqual([small.left, small.width], [8, 304]);
  });

  it('never asks for a negative height', () => {
    const tall = { top: -50, bottom: 900, left: 50, width: 300 };
    assert.equal(dropdown({ anchor: tall, viewport, visible, content: { width: 200, height: 100 } }).maxHeight, 0);
  });
});

describe('sheet', () => {
  it('sits on the bottom of what’s visible, as tall as its list up to three quarters of it', () => {
    assert.deepEqual(sheet({ viewport, visible, content: { height: 200 } }), { bottom: 0, height: 200, tallest: 200 });
    assert.equal(sheet({ viewport, visible, content: { height: 2000 } }).height, 600);
  });

  it('rises above a phone keyboard', () => {
    const at = sheet({ viewport, visible: { top: 0, height: 400 }, content: { height: 2000 } });
    assert.deepEqual([at.bottom, at.height], [400, 300]);
  });

  it('keeps its height while its list is filtered down', () => {
    const before = sheet({ viewport, visible, content: { height: 500 } });
    assert.equal(sheet({ viewport, visible, content: { height: 100 }, before }).height, 500);
  });
});
