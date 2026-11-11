<script>
  import { clock } from '../lib/format.js';

  // time and buffered are seconds; chapters are { t, title } in order, the first at 0.
  let { time, length, buffered = 0, chapters = [], onseek } = $props();

  let bar = $state();
  let width = $state(0);
  let hovering = $state(false);
  let scrubbing = $state(false);
  let pointerAt = $state(0); // seconds under the pointer

  const total = $derived(length || 1);
  const position = $derived(scrubbing ? pointerAt : time);
  const segments = $derived(
    (chapters.length ? chapters : [{ t: 0, title: '' }]).map((c, i, all) => ({
      from: c.t, to: all[i + 1]?.t ?? total, title: c.title,
    })),
  );
  const fill = (segment, seconds) => Math.max(0, Math.min(1, (seconds - segment.from) / (segment.to - segment.from)));
  const chapterAt = (seconds) => segments.findLast((s) => s.from <= seconds)?.title ?? '';

  function secondsAt(event) {
    const box = bar.getBoundingClientRect();
    return Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)) * total;
  }

  function down(event) {
    if (event.button) return;
    bar.setPointerCapture(event.pointerId);
    scrubbing = true;
    pointerAt = secondsAt(event);
  }
  const move = (event) => (pointerAt = secondsAt(event));
  function up(event) {
    if (!scrubbing) return;
    scrubbing = false;
    onseek(secondsAt(event));
  }

  const steps = { ArrowLeft: -5, ArrowRight: 5, PageDown: -10, PageUp: 10 };
  function key(event) {
    const jump = steps[event.key];
    const target = jump !== undefined ? time + jump : { Home: 0, End: total }[event.key];
    if (target === undefined) return;
    event.preventDefault();
    event.stopPropagation(); // the player's own arrow keys would seek twice
    onseek(Math.max(0, Math.min(total, target)));
  }

  const tipLeft = $derived(Math.max(0, Math.min(width - 120, (pointerAt / total) * width - 60)));
</script>

<div
  class="seek"
  class:active={hovering || scrubbing}
  bind:this={bar}
  bind:clientWidth={width}
  role="slider"
  tabindex="0"
  aria-label="Seek"
  aria-valuemin="0"
  aria-valuemax={Math.round(total)}
  aria-valuenow={Math.round(time)}
  aria-valuetext="{clock(time)} of {clock(total)}"
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointerenter={() => (hovering = true)}
  onpointerleave={() => (hovering = false)}
  onkeydown={key}
>
  {#each segments as segment}
    <div class="segment" style:flex="{segment.to - segment.from} 0 0">
      <i class="buffered" style:width="{fill(segment, buffered) * 100}%"></i>
      <i class="played" style:width="{fill(segment, position) * 100}%"></i>
    </div>
  {/each}
  <b class="knob" style:left="{(position / total) * 100}%"></b>
  {#if hovering || scrubbing}
    <div class="tip" style:left="{tipLeft}px">
      {#if chapterAt(pointerAt)}<span>{chapterAt(pointerAt)}</span>{/if}
      {clock(pointerAt)}
    </div>
  {/if}
</div>

<style>
  .seek {
    position: relative; display: flex; gap: 2px; align-items: center; height: 20px; cursor: pointer;
    touch-action: none; outline: none;
  }
  .segment { position: relative; height: 3px; background: rgb(255 255 255 / 0.3); transition: height 0.1s; }
  .active .segment, .seek:focus-visible .segment { height: 5px; }
  .segment i { position: absolute; inset: 0 auto 0 0; display: block; }
  .buffered { background: rgb(255 255 255 / 0.4); }
  .played { background: var(--brand, #f03); }

  .knob {
    position: absolute; top: 50%; width: 13px; height: 13px; margin: -6.5px 0 0 -6.5px; border-radius: 50%;
    background: var(--brand, #f03); transform: scale(0); transition: transform 0.1s; pointer-events: none;
  }
  .active .knob, .seek:focus-visible .knob { transform: scale(1); }

  .tip {
    position: absolute; bottom: 24px; width: 120px; text-align: center; pointer-events: none;
    padding: 4px 8px; border-radius: var(--r-sm); background: rgb(0 0 0 / 0.8); color: #fff;
    font-size: var(--fs-xs); font-weight: var(--fw-medium); line-height: 1.3;
  }
  .tip span { display: block; font-weight: var(--fw-regular, 400); opacity: 0.85; }
</style>
