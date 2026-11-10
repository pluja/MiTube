<!-- An event (a trip, a party, a Christmas): cover, title, how many videos, who. -->
<script>
  import { eventUrl } from '../lib/router.svelte.js';
  import { hue } from '../lib/format.js';

  let { event } = $props();
  const who = $derived(event.people.slice(0, 3).join(', ') + (event.people.length > 3 ? '…' : ''));
</script>

<a class="card" href={eventUrl(event.id)}>
  <div class="cover" style:--h={hue(event.id)}>
    {#if event.thumb}<img src={event.thumb} alt="" loading="lazy" />{/if}
    <span class="count">{event.count} videos</span>
  </div>
  <h3>{event.title}</h3>
  {#if who}<p>{who}</p>{/if}
</a>

<style>
  .card { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .cover {
    position: relative; aspect-ratio: 16 / 9; border-radius: var(--r-md); overflow: hidden; margin-bottom: var(--sp-2);
    background: hsl(var(--h) 40% 50%);
    /* a hint of a stack: it's several videos */
    box-shadow: 6px -6px 0 -2px var(--bg), 6px -6px 0 0 var(--surface-hover);
  }
  img { width: 100%; height: 100%; object-fit: cover; }
  .count { position: absolute; right: 8px; bottom: 8px; padding: 2px 6px; border-radius: 4px; background: rgb(0 0 0 / 0.75); color: #fff; font-size: var(--fs-xs); font-weight: var(--fw-medium); }
  h3 { font-size: var(--fs-md); font-weight: var(--fw-bold); line-height: 22px; }
  p { color: var(--text-2); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
