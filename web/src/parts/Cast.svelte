<!--
  Who is in the video, most on screen first, each on a lane of one shared
  timeline. Clicking a lane jumps to that person near there.
  open: whether everyone is listed, not just the first few.
-->
<script>
  import Avatar from '../ui/Avatar.svelte';
  import Age from '../ui/Age.svelte';
  import Button from '../ui/Button.svelte';
  import { clock, plural } from '../lib/format.js';
  import { byScreenTime } from '../lib/people.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { player, seekTo } from '../lib/player.svelte.js';

  // cast: who the faces found, and when each is on screen
  let { video, cast = [], open = $bindable(false) } = $props();

  const first = 6;
  const everyone = $derived(byScreenTime(video, cast));
  const shown = $derived(open ? everyone : everyone.slice(0, first));
  const hidden = $derived(everyone.slice(first));
  const length = $derived(video.duration || 0);
  const timed = $derived(length > 0 && everyone.some((p) => p.spans.length));
  const playing = $derived(player.video?.id === video.id);
  const at = (seconds) => `${Math.min(100, (seconds / length) * 100)}%`;
  const onScreen = (p, t) => p.spans.some((s) => s.from <= t && t < s.to);

  // About five labels, on round times.
  const ticks = $derived.by(() => {
    const step = [10, 30, 60, 120, 300, 600, 900, 1800, 3600].find((s) => length / s <= 5) ?? 7200;
    const out = [];
    for (let t = 0; t < length - step * 0.4; t += step) out.push(t);
    return [...out, length];
  });

  let overlay = $state();
  let hover = $state(null); // seconds under the pointer, over a lane
  const timeAt = (event) => {
    const box = overlay.getBoundingClientRect();
    return Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)) * length;
  };
  const nearest = (p, t) => (onScreen(p, t) ? t : (p.spans.find((s) => s.from > t) ?? p.spans.at(-1)).from);
  // From the keyboard: their next appearance, round to the first after the last.
  const next = (p) => (p.spans.find((s) => s.from > (playing ? player.time + 1 : -1)) ?? p.spans[0]).from;
  const here = (t) => everyone.filter((p) => onScreen(p, t)).length;
</script>

{#if everyone.length}
  <section class="cast" id="cast" aria-label="Who is in this video">
    <h2>In this video{#if timed}<small>{plural(everyone.length, 'person', 'people')} · most on screen first</small>{/if}</h2>

    {#if timed}
      <div class="axis" aria-hidden="true">
        <span></span>
        <div class="ticks">{#each ticks as t, i}<span class:end={i === ticks.length - 1} style:left={at(t)}>{clock(t)}</span>{/each}</div>
      </div>
    {/if}

    <div class="lanes">
      {#each shown as p (p.name)}
        <div class="lane" class:on={playing && onScreen(p, player.time)}>
          <a class="who" href={personUrl(p.name)}>
            <Avatar name={p.name} size={22} />
            <span class="name">{p.name}</span>
            <Age name={p.name} date={video.date} />
          </a>
          {#if timed}
            <!-- A click jumps near where it lands; the keyboard, to their next moment on screen. -->
            <button type="button" class="track" disabled={!p.spans.length} aria-label="Jump to {p.name}’s next moment on screen"
              onclick={(e) => seekTo(e.detail ? nearest(p, timeAt(e)) : next(p))}
              onpointermove={(e) => (hover = timeAt(e))} onpointerleave={() => (hover = null)}>
              {#each p.spans as span}<i style:left={at(span.from)} style:width="max({at(span.to - span.from)}, 4px)"></i>{/each}
            </button>
          {/if}
        </div>
      {/each}
      {#if timed}
        <div class="overlay" bind:this={overlay} aria-hidden="true">
          {#if playing}<i class="now" style:left={at(player.time)}></i>{/if}
          {#if hover != null}<i class="hover" style:left={at(hover)}><b>{clock(hover)} · {here(hover)} on screen</b></i>{/if}
        </div>
      {/if}
    </div>

    {#if hidden.length}
      <Button variant="tonal" size="sm" onclick={() => (open = !open)}>
        {#if !open}<span class="faces">{#each hidden.slice(0, 3) as p (p.name)}<Avatar name={p.name} size={20} />{/each}</span>{/if}
        {open ? 'Show fewer' : `Show all ${everyone.length}`}
      </Button>
    {/if}
  </section>
{/if}

<style>
  .cast { --label: 210px; margin-top: var(--sp-4); scroll-margin-top: calc(var(--topbar-h) + var(--sp-4)); }
  h2 { display: flex; align-items: baseline; gap: var(--sp-2); font-size: var(--fs-md); margin-bottom: var(--sp-2); }
  h2 small { color: var(--text-2); font-size: var(--fs-xs); font-weight: 400; }

  .axis, .lane { display: grid; grid-template-columns: var(--label) 1fr; column-gap: var(--sp-3); align-items: center; }
  .ticks { position: relative; height: 18px; margin-right: 4px; color: var(--text-2); font-size: 11px; font-variant-numeric: tabular-nums; }
  .ticks span { position: absolute; transform: translateX(-50%); }
  .ticks span:first-child { transform: none; }
  .ticks span.end { transform: translateX(-100%); }

  .lanes { position: relative; margin-bottom: var(--sp-2); }
  .lane { min-height: 30px; border-radius: var(--r-sm); }
  .lane:hover { background: var(--surface); }
  .who { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; padding-left: 4px; font-weight: var(--fw-medium); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who:hover .name { text-decoration: underline; }
  .who :global(.avatar) { transition: box-shadow var(--dur); }
  .on .who :global(.avatar) { box-shadow: 0 0 0 2px var(--bg), 0 0 0 4px var(--focus); }

  .track { position: relative; display: block; width: auto; height: 30px; margin-right: 4px; padding: 0; border: 0; background: none; cursor: pointer; }
  .track:disabled { cursor: default; }
  .track:focus-visible { outline: 2px solid var(--text); outline-offset: -2px; border-radius: var(--r-sm); }
  .track::before {
    content: ""; position: absolute; left: 0; right: 0; top: 50%; height: 2px; margin-top: -1px;
    border-radius: 1px; background: var(--surface-hover);
  }
  .track i {
    position: absolute; top: 50%; height: 6px; margin-top: -3px; border-radius: 3px;
    background: var(--focus); opacity: 0.55; transition: opacity var(--dur);
  }
  .lane:hover .track i, .on .track i, .track:focus-visible i { opacity: 1; }

  .overlay { position: absolute; top: 0; bottom: 0; left: calc(var(--label) + var(--sp-3)); right: 4px; pointer-events: none; }
  .overlay i { position: absolute; top: 0; bottom: 0; }
  .now { width: 2px; margin-left: -1px; border-radius: 1px; background: var(--text); }
  .hover { width: 1px; background: var(--text-2); }
  .hover b {
    position: absolute; bottom: 100%; left: 50%; transform: translate(-50%, -2px); padding: 2px 8px; border-radius: 6px;
    background: var(--badge-bg); color: #fff; font-size: var(--fs-xs); font-weight: var(--fw-medium); white-space: nowrap;
  }

  .faces { display: inline-flex; margin-right: 2px; }
  .faces :global(.avatar + .avatar) { margin-left: -6px; box-shadow: 0 0 0 2px var(--surface); }

  @media (max-width: 655px) { .cast { --label: 128px; } }
</style>
