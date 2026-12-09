<!-- badge: a snippet given each video, shown on its thumbnail. -->
<script>
  import Shelf from './Shelf.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  let { title, hint, more, items, badge } = $props();
</script>

{#if items.length}
  <Shelf {title} {hint} {more}>{#each items as v (v.id)}<VideoCard video={v} {badge} />{/each}</Shelf>
{/if}
