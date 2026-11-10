<!-- Every event, newest first: videos filmed close together, grouped by MiTube. -->
<script>
  import Page from '../ui/Page.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import EventCard from '../parts/EventCard.svelte';
  import { api } from '../lib/api.js';
  import { store } from '../lib/store.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';

  let events = $state(null);
  let shown = $state(48);
  $effect(() => {
    store.version;
    api.events().then((r) => (events = r)).catch((e) => showToast(e.message));
  });
</script>

<Page title="Events" width="wide">
  {#snippet subtitle()}<p class="sub">Videos filmed within a day of each other, in the same country, at least three of them.</p>{/snippet}
  {#if events?.length === 0}
    <EmptyState icon="calendar" title="No events yet">When a few videos are filmed close together, they show up here as one.</EmptyState>
  {:else if events}
    <div class="grid">
      {#each events.slice(0, shown) as e (e.id)}<EventCard event={e} />{/each}
    </div>
    {#if shown < events.length}
      <button class="more" type="button" onclick={() => (shown += 48)}>Show more ({events.length - shown} left)</button>
    {/if}
  {/if}
</Page>

<style>
  .sub { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-1); }
  .grid { display: grid; gap: var(--sp-5) var(--sp-4); grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr)); }
  .more { align-self: center; padding: var(--sp-2) var(--sp-4); border: 0; border-radius: var(--r-pill); background: var(--surface); cursor: pointer; }
  .more:hover { background: var(--surface-hover); }
</style>
