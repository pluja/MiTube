<script>
  import { duration, hue } from '../lib/format.js';
  import { getProgress } from '../lib/progress.svelte.js';
  import { videoSrc } from '../lib/api.js';

  // badge: a snippet given the video, shown in the top corner
  let { video, preview = false, radius = 'var(--r-md)', badge } = $props();

  let previewing = $state(false);
  let timer;
  const progress = $derived(video.duration ? Math.min(1, getProgress(video.id) / video.duration) : 0);

  function enter(e) {
    if (!preview || e.pointerType !== 'mouse') return;
    timer = setTimeout(() => (previewing = true), 600);
  }
  function leave() {
    clearTimeout(timer);
    previewing = false;
  }
  $effect(() => () => clearTimeout(timer));
</script>

<div
  class="thumb"
  style:--radius={radius}
  style:--h={hue(video.id)}
  onpointerenter={enter}
  onpointerleave={leave}
  role="presentation"
>
  {#if video.thumb}
    <img src={video.thumb} alt="" loading="lazy" decoding="async" />
  {:else}
    <div class="fallback">{video.title}</div>
  {/if}
  {#if previewing}
    <video
      src="{videoSrc(video.id)}#t={Math.floor((video.duration || 0) * 0.2)}"
      muted autoplay playsinline preload="auto"
    ></video>
  {/if}
  {#if badge && !previewing}<span class="badge corner">{@render badge(video)}</span>{/if}
  {#if video.duration && !previewing}<span class="badge">{duration(video.duration)}</span>{/if}
  {#if progress > 0}<span class="progress" style:--p={progress}></span>{/if}
</div>

<style>
  .thumb {
    position: relative; aspect-ratio: 16 / 9; overflow: hidden;
    border-radius: var(--radius); background: var(--surface);
  }
  img, video, .fallback { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  video { background: #000; }
  .fallback {
    display: grid; place-items: center; padding: var(--sp-4); text-align: center;
    background: linear-gradient(135deg, hsl(var(--h) 60% 55%), hsl(calc(var(--h) + 40) 60% 40%));
    color: #fff; font-weight: var(--fw-bold); font-size: var(--fs-md);
  }
  .badge {
    position: absolute; right: 6px; bottom: 6px; padding: 1px 4px; border-radius: 4px;
    background: var(--badge-bg); color: #fff; font-size: var(--fs-xs); font-weight: var(--fw-medium);
  }
  .corner { right: auto; bottom: auto; left: 6px; top: 6px; }
  .corner :global(*) { color: inherit; }
  .corner:empty { display: none; }
  .progress { position: absolute; left: 0; right: 0; bottom: 0; height: 4px; background: rgb(255 255 255 / 0.4); }
  .progress::after {
    content: ''; position: absolute; inset: 0; background: var(--brand);
    transform-origin: left; transform: scaleX(var(--p));
  }
  .thumb:has(.progress) .badge:not(.corner) { bottom: 10px; }
</style>
