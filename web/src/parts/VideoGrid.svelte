<!--
  The video grid with infinite scroll, for a set of filters (year, tag,
  person). Handles loading, offline and empty states.
  children: shown above the grid once there are videos (e.g. home shelves).
  empty: shown when nothing matches.
-->
<script>
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { session } from '../lib/session.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let { filters = {}, empty, children } = $props();

  const PAGE = 36;
  let items = $state([]);
  let total = $state(0);
  let loading = $state(true);
  let error = $state('');
  let sentinel = $state();
  let req = 0;

  async function load(reset) {
    const id = ++req;
    loading = true;
    try {
      const r = await api.videos({ ...filters, offset: reset ? 0 : items.length, limit: PAGE });
      if (id !== req) return;
      items = reset ? r.items : [...items, ...r.items];
      total = r.total;
      error = '';
    } catch (e) {
      if (id === req) error = e.message;
    } finally {
      if (id === req) loading = false;
    }
  }

  $effect(() => {
    JSON.stringify(filters); store.version; // re-fetch when either changes
    items = [];
    load(true);
  });

  // Infinite scroll: fetch the next page when the sentinel nears the viewport.
  $effect(() => {
    if (!sentinel) return;
    const io = new IntersectionObserver(([e]) => {
      if (e.isIntersecting && !loading && items.length < total) load(false);
    }, { rootMargin: '800px' });
    io.observe(sentinel);
    return () => io.disconnect();
  });
</script>

{#if error}
  {#if session.offline || !navigator.onLine}
    <EmptyState icon="cloud-off" title="You're offline">
      <p style="margin-bottom: 16px">Videos saved on this device still play.</p>
      <Button href="/offline" variant="filled">Saved offline</Button>
    </EmptyState>
  {:else}
    <EmptyState icon="refresh" title="Couldn't load videos">{error}</EmptyState>
  {/if}
{:else if !loading && !store.facets.loading && items.length === 0}
  {#if empty}{@render empty()}{:else}<EmptyState icon="search" title="Nothing here yet" />{/if}
{:else}
  {@render children?.()}
  <div class="grid">
    {#each items as v (v.id)}<VideoCard video={v} />{/each}
    {#if loading || store.facets.loading}{#each { length: items.length ? 4 : 12 } as _}<VideoCard />{/each}{/if}
  </div>
  <div bind:this={sentinel}></div>
{/if}

<style>
  .grid {
    display: grid; gap: 40px var(--sp-4);
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  }
  @media (max-width: 655px) {
    .grid { margin: 0 calc(var(--gutter) * -1); }
    .grid :global(.thumb) { border-radius: 0; }
    .grid :global(.info) { padding: 0 var(--gutter); }
  }
</style>
