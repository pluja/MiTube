<!--
  children: shown above the grid, also while it loads, unless there's nothing to show.
  variant: grid | row (a list, as in search results)
  picturesFailed: set when a search couldn't look inside the pictures.
  loaded: set once the first page for these filters is in, as `total` is only then.
  A video found by what's in its pictures opens at the moment it's seen.
-->
<script>
  import { untrack } from 'svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { appendUnseen, fetchFirst } from '../lib/fetching.js';
  import { clock } from '../lib/format.js';
  import { refreshFailed } from '../lib/pageData.svelte.js';
  import { keep, recall } from '../lib/pageMemory.js';
  import { watchAtUrl } from '../lib/router.svelte.js';
  import { session } from '../lib/session.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let {
    filters = {}, variant = 'grid', total = $bindable(0), picturesFailed = $bindable(false), loaded = $bindable(false), empty, children,
  } = $props();

  const PAGE = 36;
  const MOST = 200; // the most the server sends at once
  let items = $state([]);
  let loading = $state(''); // first | more | again (those shown, quietly)
  let error = $state('');
  let failedLoad = ''; // the kind of load to try again
  let sentinel = $state();
  let fetched = $state(0); // how far into the server's list the pages reach
  let shownFilters = ''; // the filters the items are for, as JSON
  let shownVersion;
  let req = 0;

  async function load(kind) {
    const id = ++req;
    loading = kind;
    const asked = { ...filters };
    const fetchPage = (offset, limit) => api.videos({ ...asked, offset, limit });
    try {
      const more = kind === 'more';
      const r = more ? await fetchPage(fetched, PAGE) : await fetchFirst(Math.max(fetched, PAGE), MOST, fetchPage);
      if (id !== req) return;
      // Videos found by their pictures move up as more are indexed.
      items = more ? appendUnseen(items, r.items) : r.items;
      fetched = more ? fetched + r.items.length : r.fetched;
      total = r.total;
      picturesFailed = r.picturesFailed;
      loaded = true;
      error = '';
    } catch (e) {
      if (id !== req) return;
      if (kind === 'again') {
        refreshFailed(e);
      } else {
        error = e.message;
        failedLoad = kind;
      }
    } finally {
      if (id === req) loading = '';
    }
  }

  function retry() {
    error = '';
    load(failedLoad);
  }

  // Other filters start over, or from what was kept of them for Back and
  // Forward; news about the library fetches those shown again, quietly.
  function show(key, version) {
    if (key === shownFilters) {
      if (version !== shownVersion) load(loaded ? 'again' : 'first');
      shownVersion = version;
      return;
    }
    shownFilters = key;
    shownVersion = version;
    error = '';
    const kept = recall('grid');
    if (kept?.filters === key) {
      items = kept.items;
      fetched = kept.fetched;
      total = kept.total;
      picturesFailed = kept.picturesFailed;
      loaded = true;
      load('again');
    } else {
      items = [];
      fetched = 0;
      loaded = false;
      load('first');
    }
  }

  $effect(() => {
    const key = JSON.stringify(filters);
    const version = store.version;
    untrack(() => show(key, version));
  });

  keep('grid', () => (loaded ? { filters: shownFilters, items: $state.snapshot(items), fetched, total, picturesFailed } : undefined));

  // A new observer reports where the sentinel is right away: after a page
  // loads, if it's still near the screen, the next one follows.
  $effect(() => {
    if (!sentinel || loading || error || fetched >= total) return;
    const io = new IntersectionObserver(([e]) => e.isIntersecting && load('more'), { rootMargin: '800px' });
    io.observe(sentinel);
    return () => io.disconnect();
  });
</script>

{#snippet seen(v)}Seen at {clock(v.seenAt)}{/snippet}

{#if error && !items.length}
  {#if session.offline || !navigator.onLine}
    <EmptyState icon="cloud-off" title="You're offline">
      <p>Videos saved on this device still play.</p>
      <Button href="/offline" variant="filled">Saved offline</Button>
    </EmptyState>
  {:else}
    <EmptyState icon="warning" title="Couldn't load the videos">{error} <Button onclick={retry}>Try again</Button></EmptyState>
  {/if}
{:else if loaded && !store.facets.loading && items.length === 0}
  {#if empty}{@render empty()}{:else}<EmptyState icon="search" title="Nothing here yet" />{/if}
{:else}
  {@render children?.()}
  <div class={variant}>
    {#each items as v (v.id)}
      {@const byPicture = v.seenAt != null}
      <VideoCard video={v} {variant} href={byPicture ? watchAtUrl(v.id, v.seenAt) : undefined} badge={byPicture ? seen : undefined} />
    {/each}
    {#if (loading && loading !== 'again') || store.facets.loading}{#each { length: items.length ? 4 : 12 } as _}<VideoCard {variant} />{/each}{/if}
  </div>
  {#if error}<EmptyState icon="warning" title="Couldn't load more videos">{error} <Button onclick={retry}>Try again</Button></EmptyState>{/if}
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
