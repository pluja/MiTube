<!--
  A panel in the top layer, so no scrolling or clipping parent cuts it off,
  lined up under anchor, or above it when there's more room there. Render it
  only while open.
  onoutside: when set, a click outside the panel calls it instead of reaching
  the page, and on narrow screens the panel rises from the bottom as a sheet.
  Without it, clicks go through and the panel stays by its anchor.
-->
<script>
  import { dropdown, sheet as alongTheBottom, usesSheet } from '../lib/placement.js';
  let { anchor, onoutside, children } = $props();
  let layer = $state();
  let panel = $state();
  let sheet = $state(false);
  let content; // the panel's natural { width, height }, measured again when its list changes
  let placed = null; // where it went last, so it can stay there
  let pressedOutside = false; // a click outside counts only if it started there: not a drag out of the panel

  // The visual viewport, not the layout one: on phones the keyboard covers the bottom of the latter.
  function visibleArea() {
    const view = window.visualViewport;
    return view ? { top: view.offsetTop, height: view.height } : { top: 0, height: layer.clientHeight };
  }

  // Only the width is let go to measure: letting the height go would scroll the list back.
  function measure() {
    const style = panel.style;
    const { width, left } = style;
    Object.assign(style, { width: '', left: '0px' });
    const naturalWidth = panel.offsetWidth;
    Object.assign(style, { width, left });
    const { paddingTop, paddingBottom } = getComputedStyle(panel);
    const scrolledOut = [...panel.children].reduce((sum, child) => sum + child.scrollHeight - child.clientHeight, 0);
    content = { width: naturalWidth, height: panel.offsetHeight - parseFloat(paddingTop) - parseFloat(paddingBottom) + scrolledOut };
  }

  function position() {
    const viewport = { width: layer.clientWidth, height: layer.clientHeight };
    const visible = visibleArea();
    const asSheet = !!onoutside && usesSheet(viewport);
    const before = placed?.asSheet === asSheet ? placed : null;
    sheet = asSheet;
    const style = panel.style;
    if (asSheet) {
      placed = { ...alongTheBottom({ viewport, visible, content, before }), asSheet };
      // The sheet's padding keeps its list clear of the phone's home bar: height is on top of it.
      Object.assign(style, { left: '', top: '', width: '', maxHeight: '', bottom: `${placed.bottom}px`,
        height: `calc(${placed.height}px + env(safe-area-inset-bottom))` });
      return;
    }
    placed = { ...dropdown({ anchor: anchor.getBoundingClientRect(), viewport, visible, content, before }), asSheet };
    const px = (n) => (n === undefined ? '' : `${n}px`);
    Object.assign(style, { height: '', left: px(placed.left), width: px(placed.width), maxHeight: px(placed.maxHeight),
      top: px(placed.top), bottom: px(placed.bottom) });
  }

  $effect(() => {
    // Where popovers aren't supported, the layer's fixed position and z-index stand in.
    layer.showPopover?.();
  });

  $effect(() => {
    measure();
    position();
    let frame = 0;
    let resized = false;
    const update = () => {
      frame = 0;
      if (resized) measure();
      resized = false;
      position();
    };
    const later = () => (frame ||= requestAnimationFrame(update));
    const onresize = () => {
      resized = true;
      later();
    };
    const onscroll = (e) => !(e.target instanceof Node && panel.contains(e.target)) && later();
    // Typing changes the list, which can outgrow the room it was given.
    const changes = new MutationObserver(() => {
      measure();
      position();
    });
    changes.observe(panel, { childList: true, subtree: true, characterData: true });
    const view = window.visualViewport;
    addEventListener('resize', onresize);
    addEventListener('scroll', onscroll, true);
    view?.addEventListener('resize', onresize);
    view?.addEventListener('scroll', onscroll);
    return () => {
      cancelAnimationFrame(frame);
      changes.disconnect();
      removeEventListener('resize', onresize);
      removeEventListener('scroll', onscroll, true);
      view?.removeEventListener('resize', onresize);
      view?.removeEventListener('scroll', onscroll);
    };
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="layer" class:catch={onoutside} class:sheet popover="manual" bind:this={layer}
  onmousedown={(e) => (pressedOutside = e.target === layer) && e.preventDefault()}
  onclick={(e) => e.target === layer && pressedOutside && onoutside?.()}>
  <!-- Pressing anywhere but a text box leaves focus where it is, so the keys still reach the field. -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="panel" class:sheet bind:this={panel}
    onmousedown={(e) => !e.target.closest('input, textarea') && e.preventDefault()}>{@render children()}</div>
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
