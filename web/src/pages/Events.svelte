<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import EventCard from '../parts/EventCard.svelte';
  import { api } from '../lib/api.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { keep, recall } from '../lib/pageMemory.js';

  const page = pageData('events', api.events);
  const events = $derived(page.data);
  let shown = $state(recall('shown') ?? 48);
  keep('shown', () => shown);
</script>

<Page title="Events" width="wide">
  {#snippet subtitle()}<p class="sub">Birthdays, yearly occasions like Christmas, and trips: three or more videos filmed a day apart at most.</p>{/snippet}
  {#if page.error}
    <EmptyState icon="warning" title="Couldn't load the events">{page.error.message} <Button onclick={page.retry}>Try again</Button></EmptyState>
  {:else if events?.length === 0}
    <EmptyState icon="calendar" title="No events yet">Birthdays, occasions like Christmas, and a few videos filmed close together show up here.</EmptyState>
  {:else if events}
    <div class="grid">
      {#each events.slice(0, shown) as e (e.id)}<EventCard event={e} />{/each}
    </div>
    {#if shown < events.length}
      <div class="more"><Button onclick={() => (shown += 48)}>Show more ({events.length - shown} left)</Button></div>
    {/if}
  {/if}
</Page>

<style>
  .sub { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-1); }
  .grid { display: grid; gap: var(--sp-5) var(--sp-4); grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr)); }
  .more { display: flex; justify-content: center; margin-top: var(--sp-4); }
</style>
