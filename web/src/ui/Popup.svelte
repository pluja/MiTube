<!--
  A panel in the top layer, so no scrolling or clipping parent cuts it off,
  lined up under anchor, or above it when there's more room there. Render it
  only while open.
  onoutside: when set, a click outside the panel calls it instead of reaching
  the page, and on narrow screens the panel rises from the bottom as a sheet.
  Without it, clicks go through and the panel stays by its anchor.
-->
<script>
  let { anchor, onoutside, children } = $props();
  let layer = $state();
  let panel = $state();
  let sheet = $state(false);
  let sheetHeight = 0; // kept as first measured, so filtering doesn't make the sheet jump

  const GAP = 4;
  const EDGE = 8; // kept free at the viewport's sides
  const MAX_WIDTH = 400;
  const MAX_HEIGHT = 360;
  const SHEET_UNDER = 600; // viewport width
  const SHEET_SHARE = 0.75; // of the visible height

  const clamp = (n, min, max) => Math.max(min, Math.min(n, max));

  // The visual viewport, not the layout one: on phones the keyboard covers the bottom of the latter.
  function visible() {
    const view = window.visualViewport;
    return view ? { top: view.offsetTop, height: view.height } : { top: 0, height: layer.clientHeight };
  }

  function place() {
    const width = layer.clientWidth;
    const height = layer.clientHeight;
    const view = visible();
    const style = panel.style;
    sheet = !!onoutside && width < SHEET_UNDER;
    if (sheet) {
      const room = Math.round(view.height * SHEET_SHARE);
      Object.assign(style, { left: '', top: '', width: '', maxHeight: '', bottom: `${Math.max(height - view.top - view.height, 0)}px` });
      if (!sheetHeight) {
        style.height = '';
        sheetHeight = panel.offsetHeight - parseFloat(getComputedStyle(panel).paddingBottom);
      }
      // The sheet's padding keeps its list clear of the phone's home bar: height is on top of it.
      style.height = `calc(${Math.min(sheetHeight, room)}px + env(safe-area-inset-bottom))`;
      return;
    }
    const box = anchor.getBoundingClientRect();
    Object.assign(style, { left: '0px', top: '0px', bottom: '', width: '', height: '', maxHeight: `${MAX_HEIGHT}px` });
    const panelWidth = Math.min(Math.max(box.width, Math.min(panel.offsetWidth, MAX_WIDTH)), width - 2 * EDGE);
    style.width = `${panelWidth}px`;
    style.left = `${clamp(box.left, EDGE, width - EDGE - panelWidth)}px`;
    const below = view.top + view.height - box.bottom - GAP - EDGE;
    const above = box.top - view.top - GAP - EDGE;
    const downwards = panel.offsetHeight <= below || below >= above;
    style.maxHeight = `${Math.max(Math.min(MAX_HEIGHT, downwards ? below : above), 0)}px`;
    // Anchored by the edge next to the anchor, so the panel can shrink as its list is filtered.
    if (downwards) style.top = `${box.bottom + GAP}px`;
    else Object.assign(style, { top: '', bottom: `${height - box.top + GAP}px` });
  }

  $effect(() => {
    // Where popovers aren't supported, the layer's fixed position and z-index stand in.
    layer.showPopover?.();
  });

  $effect(() => {
    place();
    let frame = 0;
    const later = (e) => {
      if (e.target instanceof Node && panel.contains(e.target)) return;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(place);
    };
    const view = window.visualViewport;
    addEventListener('resize', later);
    addEventListener('scroll', later, true);
    view?.addEventListener('resize', later);
    view?.addEventListener('scroll', later);
    return () => {
      cancelAnimationFrame(frame);
      removeEventListener('resize', later);
      removeEventListener('scroll', later, true);
      view?.removeEventListener('resize', later);
      view?.removeEventListener('scroll', later);
    };
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="layer" class:catch={onoutside} class:sheet popover="manual" bind:this={layer}
  onmousedown={(e) => e.target === layer && e.preventDefault()}
  onclick={(e) => e.target === layer && onoutside?.()}>
  <div class="panel" class:sheet bind:this={panel}>{@render children()}</div>
</div>

<style>
  .layer {
    position: fixed; inset: 0; z-index: 200; width: auto; height: auto; max-width: none; max-height: none;
    margin: 0; padding: 0; border: 0; overflow: visible; background: transparent; color: inherit;
    pointer-events: none;
  }
  .layer.catch { pointer-events: auto; }
  .layer.sheet { background: var(--scrim); }
  .panel {
    position: absolute; display: flex; flex-direction: column; overflow: hidden; pointer-events: auto;
    border-radius: var(--r-md); background: var(--bg); box-shadow: var(--shadow), 0 0 0 1px var(--border);
    animation: appear var(--dur) var(--ease);
  }
  .panel.sheet {
    left: 0; right: 0; padding-bottom: env(safe-area-inset-bottom);
    border-radius: var(--r-md) var(--r-md) 0 0; animation-name: rise;
  }
  @keyframes appear { from { opacity: 0; transform: translateY(-4px); } }
  @keyframes rise { from { transform: translateY(100%); } }
</style>
