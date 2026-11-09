<script>
  import VideoCard from '../ui/VideoCard.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { api } from '../lib/api.js';
  import { route, query } from '../lib/router.svelte.js';

  const q = $derived((route.search, query().get('q') ?? ''));
  let res = $state(null);

  $effect(() => {
    const want = q;
    res = null;
    document.title = `${want} - MiTube`;
    api.videos({ q: want, limit: 100 }).then((r) => { if (want === q) res = r; });
  });
</script>

<div class="results">
  {#if !res}
    {#each { length: 4 } as _}<VideoCard variant="row" />{/each}
  {:else if res.items.length === 0}
    <EmptyState icon="search" title="No results for “{q}”">Try a name, a place, or a tag.</EmptyState>
  {:else}
    <p class="count">{res.total} {res.total === 1 ? 'result' : 'results'}</p>
    {#each res.items as v (v.id)}<VideoCard video={v} variant="row" />{/each}
  {/if}
</div>

<style>
  .results { display: flex; flex-direction: column; gap: var(--sp-4); max-width: 1096px; margin: 0 auto; padding: var(--sp-4) var(--gutter); }
  .count { color: var(--text-2); }
</style>
