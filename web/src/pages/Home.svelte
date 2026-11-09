<script>
  import Chip from '../ui/Chip.svelte';
  import ChipBar from '../ui/ChipBar.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import VideoRow from '../parts/VideoRow.svelte';
  import Button from '../ui/Button.svelte';
  import { session } from '../lib/session.svelte.js';
  import { isoDate } from '../lib/format.js';
  import { api } from '../lib/api.js';
  import { route, query, setTitle, filterUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  const PAGE = 36;
  const filters = $derived.by(() => {
    route.search;
    const q = query();
    return { year: q.get('year'), tag: q.get('tag'), person: q.get('person') };
  });

  let items = $state([]);
  let total = $state(0);
  let loading = $state(true);
  let error = $state('');
  let sentinel = $state();
  let req = 0;
  let resume = $state([]);
  let memories = $state({ items: [], exact: false });

  $effect(() => {
    store.version;
    api.continueWatching().then((r) => (resume = r.items)).catch(() => {});
    api.memories(isoDate()).then((r) => (memories = r)).catch(() => {});
  });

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
    filters; store.version;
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

  const chips = $derived([
    ...store.facets.years.map((y) => ({ key: 'year', value: y.value })),
    ...store.facets.tags.slice(0, 16).map((t) => ({ key: 'tag', value: t.value })),
  ]);
  const none = $derived(!filters.year && !filters.tag && !filters.person);

  $effect(() => setTitle());
</script>

<div class="home">
  <ChipBar>
    <Chip href="/" selected={none}>All</Chip>
    {#each chips as c (c.key + c.value)}
      <Chip href={filterUrl(c.key, c.value)} selected={filters[c.key] === c.value}>
        {c.key === 'tag' ? '#' : ''}{c.value}
      </Chip>
    {/each}
  </ChipBar>

  {#if filters.person}
    <header class="person">
      <Avatar name={filters.person} size={72} />
      <div><h1>{filters.person}</h1><p>{total} {total === 1 ? 'video' : 'videos'}</p></div>
    </header>
  {/if}

  {#if error}
    {#if session.offline || !navigator.onLine}
      <EmptyState icon="cloud-off" title="You're offline">
        <p style="margin-bottom: 16px">Videos saved on this device still play.</p>
        <Button href="/offline" variant="filled">Saved offline</Button>
      </EmptyState>
    {:else}
      <EmptyState icon="refresh" title="Couldn't load videos">{error}</EmptyState>
    {/if}
  {:else if !loading && items.length === 0}
    {#if none}
      <EmptyState title="Your library is empty">
        <p>Put each video in its own folder inside the library, then press <b>Rescan library</b>:</p>
        <pre>library/
  2026/
    2026-07-14_beach-day/
      video.mp4
      meta.json   (optional: created for you)</pre>
      </EmptyState>
    {:else}
      <EmptyState icon="search" title="Nothing here yet" />
    {/if}
  {:else}
    {#if none}
      <VideoRow title={memories.exact ? 'On this day' : 'This week, years ago'} items={memories.items} />
      <VideoRow title="Continue watching" items={resume} />
    {/if}
    <div class="grid">
      {#each items as v (v.id)}<VideoCard video={v} />{/each}
      {#if loading}{#each { length: items.length ? 4 : 12 } as _}<VideoCard />{/each}{/if}
    </div>
    <div bind:this={sentinel}></div>
  {/if}
</div>

<style>
  .home { padding: 0 var(--gutter) var(--sp-6); }
  .grid {
    display: grid; gap: 40px var(--sp-4);
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr));
  }
  @media (max-width: 655px) { .grid { margin: 0 calc(var(--gutter) * -1); } .grid :global(.thumb) { border-radius: 0; } .grid :global(.info) { padding: 0 var(--gutter); } }
  .person { display: flex; align-items: center; gap: var(--sp-4); margin: var(--sp-4) 0 var(--sp-6); }
  .person h1 { font-size: var(--fs-2xl); }
  .person p { color: var(--text-2); }
</style>
