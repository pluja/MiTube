<script>
  import { eventUrl } from '../lib/router.svelte.js';
  import { hue, plural } from '../lib/format.js';

  let { event } = $props();
  const who = $derived(event.people.slice(0, 3).join(', ') + (event.people.length > 3 ? '…' : ''));
</script>

<a class="card" href={eventUrl(event.id)}>
  <div class="cover" class:stack={event.count > 1} style:--h={hue(event.id)}>
    {#if event.thumb}<img src={event.thumb} alt="" loading="lazy" />{/if}
    <span class="count">{plural(event.count, 'video')}</span>
  </div>
  <h3>{event.title}</h3>
  {#if who}<p>{who}</p>{/if}
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 4px; min-width: 0; padding: 6px 6px 0 0; } /* room for the stack */
  .cover {
    position: relative; aspect-ratio: 16 / 9; border-radius: var(--r-md); overflow: hidden; margin-bottom: var(--sp-2);
    background: hsl(var(--h) 40% 50%);
  }
  .stack { box-shadow: 6px -6px 0 -2px var(--bg), 6px -6px 0 0 var(--surface-hover); } /* a hint: it's several videos */
  img { width: 100%; height: 100%; object-fit: cover; }
  .count { position: absolute; right: 8px; bottom: 8px; padding: 2px 6px; border-radius: 4px; background: var(--badge-bg); color: #fff; font-size: var(--fs-xs); font-weight: var(--fw-medium); }
  h3 { font-size: var(--fs-md); font-weight: var(--fw-bold); line-height: 22px; }
  p { color: var(--text-2); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
