<script>
  import Icon from '../ui/Icon.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import { api } from '../lib/api.js';
  import { player } from '../lib/player.svelte.js';
  import { playlistUrl, watchUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let { listId, currentId } = $props();
  let data = $state(null);

  $effect(() => {
    store.version;
    const want = listId;
    api.playlist(want).then((r) => want === listId && (data = r)).catch(() => want === listId && (data = null));
  });

  const index = $derived(data ? data.items.findIndex((v) => v.id === currentId) : -1);
  const next = $derived(index >= 0 ? data.items[index + 1] : null);

  $effect(() => {
    player.next = next ? watchUrl(next.id, listId) : null;
    return () => (player.next = null);
  });

  // The current one first in the list's box, which is positioned so offsetTop
  // counts from it. scrollIntoView would scroll the page too.
  let list = $state();
  $effect(() => {
    const current = index >= 0 ? list?.children[index] : null;
    if (current) list.scrollTop = current.offsetTop - list.firstElementChild.offsetTop;
  });
</script>

{#if data}
  <section class="queue" aria-label="Playlist">
    <header>
      <a href={playlistUrl(listId)}><Icon name="playlist" size={20} /> {data.playlist.title}</a>
      <span>{index + 1} / {data.items.length}</span>
    </header>
    <div class="items" bind:this={list}>
      {#each data.items as v (v.id)}
        <div class:current={v.id === currentId}><VideoCard video={v} variant="compact" href={watchUrl(v.id, listId)} /></div>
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
