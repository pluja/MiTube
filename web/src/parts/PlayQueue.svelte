<!--
  The videos played in turn beside the one playing, which goes on to the
  next by itself: list, a playlist's id, or event, an event's.
-->
<script>
  import Icon from '../ui/Icon.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import { player } from '../lib/player.svelte.js';
  import { loadQueue } from '../lib/queue.js';
  import { eventUrl, playlistUrl, watchUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let { list, event, currentId } = $props();
  let data = $state(null);

  $effect(() => {
    store.version;
    const want = { list, event };
    const stillWanted = () => want.list === list && want.event === event;
    loadQueue(want).then((r) => stillWanted() && (data = r)).catch(() => stillWanted() && (data = null));
  });

  const index = $derived(data ? data.videos.findIndex((v) => v.id === currentId) : -1);
  const next = $derived(index >= 0 ? data.videos[index + 1] : null);

  $effect(() => {
    player.next = next ? watchUrl(next.id, { list, event }) : null;
    return () => (player.next = null);
  });

  // The current one first in the list's box, which is positioned so offsetTop
  // counts from it. scrollIntoView would scroll the page too.
  let box = $state();
  $effect(() => {
    const current = index >= 0 ? box?.children[index] : null;
    if (current) box.scrollTop = current.offsetTop - box.firstElementChild.offsetTop;
  });
</script>

{#if data}
  <section class="queue" aria-label={list ? 'Playlist' : 'Event'}>
    <header>
      <a href={list ? playlistUrl(list) : eventUrl(event)}><Icon name={list ? 'playlist' : 'calendar'} size={20} /> {data.title}</a>
      <span>{index + 1} / {data.videos.length}</span>
    </header>
    <div class="items" bind:this={box}>
      {#each data.videos as v (v.id)}
        <div class:current={v.id === currentId}><VideoCard video={v} variant="compact" href={watchUrl(v.id, { list, event })} /></div>
      {/each}
    </div>
  </section>
{/if}

<style>
  .queue { border: 1px solid var(--border); border-radius: var(--r-md); overflow: hidden; margin-bottom: var(--sp-4); }
  header { display: flex; justify-content: space-between; align-items: center; gap: var(--sp-2); padding: var(--sp-3) var(--sp-4); background: var(--surface); }
  header a { display: flex; align-items: center; gap: var(--sp-2); font-weight: var(--fw-bold); }
  header span { color: var(--text-2); font-size: var(--fs-xs); }
  .items { position: relative; max-height: 420px; overflow-y: auto; padding: var(--sp-2); display: flex; flex-direction: column; gap: var(--sp-1); }
  .items > div { padding: 4px; border-radius: var(--r-sm); }
  .current { background: var(--surface-hover); }
</style>
