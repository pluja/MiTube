<!-- One event: its title, then its videos. -->
<script>
  import Page from '../ui/Page.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { api } from '../lib/api.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  let { id } = $props();
  let event = $state(null);
  let error = $state('');
  $effect(() => {
    store.version;
    api.event(id).then((r) => (event = r)).catch((e) => (error = e.message));
  });
</script>

{#if error}
  <EmptyState icon="calendar" title="This event isn't here anymore">{error}</EmptyState>
{:else if event}
  <Page title={event.title} width="wide">
    {#snippet subtitle()}
      <p class="sub">
        {event.count} videos{#each event.people as p, i}{i ? ', ' : ' · '}<a href={personUrl(p)}>{p}</a>{/each}
      </p>
    {/snippet}
    <VideoGrid filters={{ from: event.from, to: event.to, order: 'oldest' }} />
  </Page>
{/if}

<style>
  .sub { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-1); }
  .sub a:hover { color: var(--text); text-decoration: underline; }
</style>
