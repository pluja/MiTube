<script>
  import { plural } from '../lib/format.js';
  import Chip from '../ui/Chip.svelte';
  import ChipBar from '../ui/ChipBar.svelte';
  import ChipSelect from '../ui/ChipSelect.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { api } from '../lib/api.js';
  import { route, query, navigate, setTitle } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  const FILTERS = [
    { key: 'year', facet: 'years', label: 'Year', any: 'Any year' },
    { key: 'person', facet: 'people', label: 'People', any: 'Anyone' },
    { key: 'author', facet: 'authors', label: 'Filmed by', any: 'Anyone' },
    { key: 'place', facet: 'places', label: 'Place', any: 'Anywhere' },
    { key: 'camera', facet: 'cameras', label: 'Camera', any: 'Any camera' },
    { key: 'tag', facet: 'tags', label: 'Tag', any: 'Any tag' },
    { key: 'source', facet: 'sources', label: 'Source', any: 'Any source' },
  ];

  const ORDERS = [{ value: 'newest', label: 'Newest first' }, { value: 'oldest', label: 'Oldest first' }];

  const params = $derived(Object.fromEntries(query()));
  const q = $derived(params.q ?? '');
  // With nothing searched, the best match is the newest: no need to offer it twice.
  const orders = $derived(q ? ORDERS : ORDERS.slice(1));
  const order = $derived(!q && params.order === 'newest' ? '' : params.order ?? '');
  const filtered = $derived(Object.keys(params).some((k) => k !== 'q'));
  let total = $state(0);
  let loaded = $state(false);
  let picturesFailed = $state(false);
  const noPictures = "Couldn't look inside the videos' pictures just now.";
  let facets = $state({});

  $effect(() => {
    const want = params;
    store.version;
    setTitle(q || 'Browse');
    api.facets(want).then((f) => { if (want === params) facets = f; }).catch(() => {});
  });

  function set(changes) {
    const p = query();
    for (const [k, v] of Object.entries(changes)) v ? p.set(k, v) : p.delete(k);
    navigate(`/results?${p}`);
  }

  const decade = (from, to) => from?.match(/^(\d{3})0-01-01$/) && to === `${from.slice(0, 3)}9-12-31` ? `${from.slice(0, 4)}s` : '';
  const range = $derived(decade(params.from, params.to) || [params.from, params.to].filter(Boolean).join(' – '));
  const clear = $derived(q ? `/results?q=${encodeURIComponent(q)}` : '/results');
</script>

<div class="results">
  {#if q}<h1 class="searched">Results for “{q}”</h1>{/if}
  <ChipBar>
    {#if range}<Chip selected onclick={() => set({ from: '', to: '' })}>{range} ×</Chip>{/if}
    {#each FILTERS as f (f.key)}
      {@const options = facets[f.facet] ?? []}
      {#if params[f.key] || options.length > 1}
        <ChipSelect label={f.label} any={f.any} value={params[f.key] ?? ''} {options} onchange={(v) => set({ [f.key]: v })} />
      {/if}
    {/each}
    <ChipSelect label={q ? 'Best match' : 'Newest first'} name="Sort order" any={q ? 'Best match' : 'Newest first'} value={order}
      options={orders} onchange={(v) => set({ order: v })} />
    {#if filtered}<Chip href={clear}>Clear filters</Chip>{/if}
  </ChipBar>

  <VideoGrid filters={params} variant="row" bind:total bind:loaded bind:picturesFailed>
    <p class="count" class:pending={!loaded}>{plural(total, 'video')}</p>
    {#if picturesFailed}<p class="note">{noPictures} These are the videos whose words match.</p>{/if}
    {#snippet empty()}
      <EmptyState icon="search" title={q ? `No results for “${q}”` : 'No videos match'}>
        {#if picturesFailed}{noPictures} Try again in a minute.{:else if filtered}Try fewer filters.{:else}Try a name, a place, or a tag.{/if}
      </EmptyState>
    {/snippet}
  </VideoGrid>
</div>

<style>
  .results { max-width: 1096px; margin: 0 auto; padding: 0 var(--gutter) var(--sp-6); }
  .count, .note { margin-bottom: var(--sp-4); color: var(--text-2); }
  .pending { visibility: hidden; }
  /* Phones hide the search box once a search is made; wider screens show it in the box. */
  .searched { display: none; }
  @media (max-width: 655px) {
    .searched { display: block; margin-top: var(--sp-3); font-size: var(--fs-lg); overflow-wrap: anywhere; }
  }
</style>
