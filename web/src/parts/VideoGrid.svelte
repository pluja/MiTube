<!--
  children: shown above the grid, also while it loads, unless there's nothing to show.
  variant: grid | row (a list, as in search results)
  picturesFailed: set when a search couldn't look inside the pictures.
  loaded: set once the first page for these filters is in, as `total` is only then.
  queue: what a video opened plays on through, as watchUrl takes it ({ event }).
  A video found by what's in its pictures, or by what's said in it, opens at the moment it's seen or said.
-->
<script>
  import { untrack } from 'svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { appendUnseen, fetchFirst, oneAtATime } from '../lib/fetching.js';
  import { foundAt } from '../lib/format.js';
  import { refreshFailed } from '../lib/pageData.svelte.js';
  import { keep, recall } from '../lib/pageMemory.js';
  import { watchAtUrl, watchUrl } from '../lib/router.svelte.js';
  import { session } from '../lib/session.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let {
    filters = {}, variant = 'grid', total = $bindable(0), picturesFailed = $bindable(false), loaded = $bindable(false), queue, empty, children,
  } = $props();

  const PAGE = 36;
  const MOST = 200; // the most the server sends at once
  let items = $state([]);
  let loading = $state(''); // first | more: the list is growing
  let error = $state('');
  let failedLoad = ''; // first | more: the load to try again
  let sentinel = $state();
  let fetched = $state(0); // how far into the server's list the pages reach
  let shownFilters = ''; // the filters the items are for, as JSON
  let shownVersion;
  let generation = 0; // other filters start a new one: older answers don't count

  const pagesOf = (asked) => (offset, limit) => api.videos({ ...asked, offset, limit });

  // The first page for these filters, or the next one.
  async function grow(kind) {
    const first = kind === 'first';
    const gen = first ? ++generation : generation;
    loading = kind;
    try {
      const r = await pagesOf(filters)(first ? 0 : fetched, PAGE);
      if (gen !== generation) return;
      // Videos found by their pictures move up as more are indexed.
      items = first ? r.items : appendUnseen(items, r.items);
      fetched = (first ? 0 : fetched) + r.items.length;
      total = r.total;
      picturesFailed = r.picturesFailed;
      loaded = true;
      error = '';
    } catch (e) {
      if (gen !== generation) return;
      error = e.message;
      failedLoad = kind;
    } finally {
      if (gen === generation) loading = '';
    }
  }

  // Those shown, fetched again and swapped in without a flicker; pages
  // added meanwhile stay after them. One at a time: news during a long one
  // makes one more, so a deep list still updates while news keeps coming.
  const refresh = oneAtATime(async () => {
    if (!loaded) return;
    const gen = generation;
    const shownBefore = items.length;
    const fetchedBefore = fetched;
    try {
      const r = await fetchFirst(Math.max(fetchedBefore, PAGE), MOST, pagesOf({ ...filters }), () => gen === generation);
      if (gen !== generation) return;
      items = appendUnseen(r.items, items.slice(shownBefore));
      fetched = r.fetched + fetched - fetchedBefore;
      total = r.total;
      picturesFailed = r.picturesFailed;
      error = '';
    } catch (e) {
      if (gen !== generation) return;
      if (e.status !== 404) {
        refreshFailed(e);
        return;
      }
      // What the filters name is gone (a deleted event): the page says so.
      items = [];
      fetched = 0;
      error = e.message;
      failedLoad = 'first';
    }
  });

  function retry() {
    error = '';
    grow(failedLoad);
  }

  // Other filters start over, or from what was kept of them for Back and
  // Forward; news about the library fetches those shown again, quietly.
  function show(key, version) {
    if (key === shownFilters) {
      if (version !== shownVersion && loaded) refresh();
      else if (version !== shownVersion) grow('first');
      shownVersion = version;
      return;
    }
    shownFilters = key;
    shownVersion = version;
    error = '';
    const kept = recall('grid');
    if (kept?.filters === key) {
      generation++;
      loading = '';
      items = kept.items;
      fetched = kept.fetched;
      total = kept.total;
      picturesFailed = kept.picturesFailed;
      loaded = true;
      refresh();
    } else {
      items = [];
      fetched = 0;
      loaded = false;
      grow('first');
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
    const io = new IntersectionObserver(([e]) => e.isIntersecting && grow('more'), { rootMargin: '800px' });
    io.observe(sentinel);
    return () => io.disconnect();
  });
</script>

{#snippet found(v)}{foundAt(v).text}{/snippet}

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
      {@const moment = foundAt(v)}
      <VideoCard video={v} {variant} href={moment ? watchAtUrl(v.id, moment.at) : watchUrl(v.id, queue)} badge={moment ? found : undefined} />
    {/each}
    {#if loading || store.facets.loading}{#each { length: items.length ? 4 : 12 } as _}<VideoCard {variant} />{/each}{/if}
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
