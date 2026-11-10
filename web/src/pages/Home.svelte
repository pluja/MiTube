<script>
  import Chip from '../ui/Chip.svelte';
  import ChipBar from '../ui/ChipBar.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoRow from '../parts/VideoRow.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { isoDate } from '../lib/format.js';
  import { api } from '../lib/api.js';
  import { route, query, setTitle, filterUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  // Filters from the URL (?year=, ?tag=…), set by chips and links elsewhere.
  const KEYS = ['year', 'tag', 'source', 'place', 'camera'];
  const filters = $derived.by(() => {
    route.search;
    const q = query();
    return Object.fromEntries(KEYS.map((k) => [k, q.get(k)]));
  });
  const none = $derived(KEYS.every((k) => !filters[k]));

  let resume = $state([]);
  let memories = $state({ items: [], exact: false, occasion: { items: [] } });
  $effect(() => {
    store.version;
    api.continueWatching().then((r) => (resume = r.items)).catch(() => {});
    api.memories(isoDate()).then((r) => (memories = r)).catch(() => {});
  });

  const chips = $derived([
    ...store.facets.years.map((y) => ({ key: 'year', value: y.value, label: y.value })),
    ...(store.facets.sources ?? []).map((s) => ({ key: 'source', value: s.value, label: `From ${s.value}` })),
    ...store.facets.tags.slice(0, 16).map((t) => ({ key: 'tag', value: t.value, label: `#${t.value}` })),
  ]);

  $effect(() => setTitle());
</script>

<div class="home">
  <ChipBar>
    <Chip href="/" selected={none}>All</Chip>
    {#if filters.place || filters.camera}<Chip href="/" selected>{filters.place ?? filters.camera} ×</Chip>{/if}
    {#each chips as c (c.key + c.value)}
      <Chip href={filterUrl(c.key, c.value)} selected={filters[c.key] === c.value}>{c.label}</Chip>
    {/each}
  </ChipBar>

  <VideoGrid {filters}>
    {#if none}
      <VideoRow title="{memories.occasion.name} through the years" items={memories.occasion.items} />
      <VideoRow title={memories.exact ? 'On this day' : 'This week, years ago'} items={memories.items} />
      <VideoRow title="Continue watching" items={resume} />
    {/if}
    {#snippet empty()}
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
    {/snippet}
  </VideoGrid>
</div>

<style>
  .home { padding: 0 var(--gutter) var(--sp-6); }
</style>
