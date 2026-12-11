<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { api } from '../lib/api.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { personUrl, watchUrl } from '../lib/router.svelte.js';
  import { plural } from '../lib/format.js';

  let { id } = $props();
  // first: the video Play all starts with, the oldest, as the grid shows them.
  const page = pageData('event', async () => {
    const [event, oldest] = await Promise.all([api.event(id), api.videos({ event: id, order: 'oldest', limit: 1 })]);
    return { ...event, first: oldest.items[0]?.id };
  });
  const event = $derived(page.data);
  const queue = $derived({ event: id });
</script>

{#if page.error?.status === 404}
  <EmptyState icon="calendar" title="This event isn't here anymore">{page.error.message}</EmptyState>
{:else if page.error}
  <EmptyState icon="warning" title="Couldn't load this event">{page.error.message} <Button onclick={page.retry}>Try again</Button></EmptyState>
{:else}
  <Page title={event?.title} width="wide">
    {#snippet subtitle()}
      {#if event}
        <p class="sub">
          {plural(event.count, 'video')}{#each event.people as p, i}{i ? ', ' : ' · '}<a href={personUrl(p)}>{p}</a>{/each}
        </p>
      {:else}
        <div class="skeleton sub loading" aria-hidden="true"></div>
      {/if}
    {/snippet}
    {#snippet actions()}
      {#if event?.first}<Button variant="filled" icon="play" href={watchUrl(event.first, queue)}>Play all</Button>{/if}
    {/snippet}
    <VideoGrid filters={{ event: id, order: 'oldest' }} {queue} />
  </Page>
{/if}

<style>
  .sub { color: var(--text-2); font-size: var(--fs-sm); margin-top: var(--sp-1); }
  .sub a:hover { color: var(--text); text-decoration: underline; }
  .loading { width: min(240px, 50vw); height: 1.4em; }
</style>
