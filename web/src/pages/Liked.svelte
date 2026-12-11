<script>
  import Page from '../ui/Page.svelte';
  import ChipSelect from '../ui/ChipSelect.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import { query, navigate } from '../lib/router.svelte.js';

  // In the address, so it stays when coming back from a video.
  const order = $derived(query().get('order') ?? '');
  const setOrder = (v) => navigate('/liked' + (v ? `?order=${v}` : ''), { replace: true });
</script>

<Page title="Liked videos" width="wide">
  {#snippet actions()}
    <ChipSelect label="Newest first" name="Sort order" any="Newest first" value={order}
      options={[{ value: 'oldest', label: 'Oldest first' }]} onchange={setOrder} />
  {/snippet}
  <VideoGrid filters={{ liked: 1, ...(order && { order }) }}>
    {#snippet empty()}
      <EmptyState icon="heart-outline" title="No liked videos yet">Like a video and it shows up here, for you only.</EmptyState>
    {/snippet}
  </VideoGrid>
</Page>
