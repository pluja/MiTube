<script>
  import Page from '../ui/Page.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { api } from '../lib/api.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { plural } from '../lib/format.js';

  let { id } = $props();
  const page = pageData('event', () => api.event(id));
  const event = $derived(page.data);
</script>

{#if page.error}
  <EmptyState icon="calendar" title="This event isn't here anymore">{page.error.message}</EmptyState>
{:else if event}
  <Page title={event.title} width="wide">
    {#snippet subtitle()}
      <p class="sub">
        {plural(event.count, 'video')}{#each event.people as p, i}{i ? ', ' : ' · '}<a href={personUrl(p)}>{p}</a>{/each}
      </p>
    {/snippet}
    <VideoGrid filters={{ event: event.id, order: 'oldest' }} />
  </Page>
{/if}

<style>
  .sub { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-1); }
  .sub a:hover { color: var(--text); text-decoration: underline; }
</style>
