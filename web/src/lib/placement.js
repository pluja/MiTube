// Where a popup's panel goes, in the viewport's pixels. viewport: { width,
// height } of the window; visible: { top, height } of the part of it not
// under a phone's keyboard; content: the panel's natural { width, height }.
// before: the last placement while it's been open, kept where it still works
// so the panel doesn't jump as its list is filtered or the page scrolls.

const GAP = 4; // between anchor and panel
const EDGE = 8; // kept free at the window's edges
const MAX_WIDTH = 400;
const MAX_HEIGHT = 360;
const SHEET_UNDER = 600; // window width
const SHEET_SHARE = 0.75; // of the visible height

const clamp = (n, min, max) => Math.max(min, Math.min(n, max));

export const usesSheet = (viewport) => viewport.width < SHEET_UNDER;

// Under anchor ({ top, bottom, left, width }), or above it when the list fits
// only there or there's more room there. { downwards, left, width, maxHeight }
// and top or bottom, whichever edge is next to the anchor.
export function dropdown({ anchor, viewport, visible, content, before }) {
  const width = Math.min(Math.max(anchor.width, Math.min(content.width, MAX_WIDTH), before?.width ?? 0), viewport.width - 2 * EDGE);
  const left = clamp(anchor.left, EDGE, viewport.width - EDGE - width);
  const below = visible.top + visible.height - anchor.bottom - GAP - EDGE;
  const above = anchor.top - visible.top - GAP - EDGE;
  const fits = (room) => Math.min(content.height, MAX_HEIGHT) <= room;
  const stays = before && fits(before.downwards ? below : above);
  const downwards = stays ? before.downwards : fits(below) || (!fits(above) && below >= above);
  const maxHeight = Math.max(Math.min(MAX_HEIGHT, downwards ? below : above), 0);
  return downwards
    ? { downwards, left, width, maxHeight, top: anchor.bottom + GAP }
    : { downwards, left, width, maxHeight, bottom: viewport.height - anchor.top + GAP };
}

// Along the bottom of what's visible: { bottom, height, tallest }.
export function sheet({ viewport, visible, content, before }) {
  const tallest = Math.max(content.height, before?.tallest ?? 0);
  return {
    bottom: Math.max(viewport.height - visible.top - visible.height, 0),
    height: Math.min(tallest, Math.round(visible.height * SHEET_SHARE)),
    tallest,
  };
}
