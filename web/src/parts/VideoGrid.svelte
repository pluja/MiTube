<!--
  children: shown above the grid, only once there are videos.
  variant: grid | row (a list, as in search results)
  picturesFailed: set when a search couldn't look inside the pictures.
  A video found by what's in its pictures opens at the moment it's seen.
-->
<script>
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { appendUnseen } from '../lib/fetching.js';
  import { clock } from '../lib/format.js';
  import { watchAtUrl } from '../lib/router.svelte.js';
  import { session } from '../lib/session.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let { filters = {}, variant = 'grid', total = $bindable(0), picturesFailed = $bindable(false), empty, children } = $props();

  const PAGE = 36;
  let items = $state([]);
  let loading = $state(true);
  let error = $state('');
  let sentinel = $state();
  let fetched = $state(0); // how far into the server's list the pages reach
  let req = 0;

  async function load(reset) {
    const id = ++req;
    loading = true;
    try {
      const offset = reset ? 0 : fetched;
      const r = await api.videos({ ...filters, offset, limit: PAGE });
      if (id !== req) return;
      // Videos found by their pictures move up as more are indexed.
      items = appendUnseen(reset ? [] : items, r.items);
      fetched = offset + r.items.length;
      total = r.total;
      picturesFailed = r.picturesFailed;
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

  // A new observer reports where the sentinel is right away: after a page
  // loads, if it's still near the screen, the next one follows.
  $effect(() => {
    if (!sentinel || loading || fetched >= total) return;
    const io = new IntersectionObserver(([e]) => e.isIntersecting && load(false), { rootMargin: '800px' });
    io.observe(sentinel);
    return () => io.disconnect();
  });
</script>

{#snippet seen(v)}Seen at {clock(v.seenAt)}{/snippet}

{#if error}
  {#if session.offline || !navigator.onLine}
    <EmptyState icon="cloud-off" title="You're offline">
      <p>Videos saved on this device still play.</p>
      <Button href="/offline" variant="filled">Saved offline</Button>
    </EmptyState>
  {:else}
    <EmptyState icon="refresh" title="Couldn't load videos">{error}</EmptyState>
  {/if}
{:else if !loading && !store.facets.loading && items.length === 0}
  {#if empty}{@render empty()}{:else}<EmptyState icon="search" title="Nothing here yet" />{/if}
{:else}
  {@render children?.()}
  <div class={variant}>
    {#each items as v (v.id)}
      {@const byPicture = v.seenAt != null}
      <VideoCard video={v} {variant} href={byPicture ? watchAtUrl(v.id, v.seenAt) : undefined} badge={byPicture ? seen : undefined} />
    {/each}
    {#if loading || store.facets.loading}{#each { length: items.length ? 4 : 12 } as _}<VideoCard {variant} />{/each}{/if}
  </div>
  <div bind:this={sentinel}></div>
{/if}

<style>
  .grid {
    display: grid; gap: 40px var(--sp-4);
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  }
  .row { display: flex; flex-direction: column; gap: var(--sp-4); }
  @media (max-width: 655px) {
    .grid { margin: 0 calc(var(--gutter) * -1); }
    .grid :global(.thumb) { border-radius: 0; }
    .grid :global(.info) { padding: 0 var(--gutter); }
  }
</style>
