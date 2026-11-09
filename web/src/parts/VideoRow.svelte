<!-- A titled, horizontally scrolling row of video cards (home page shelves). -->
<script>
  import VideoCard from '../ui/VideoCard.svelte';
  let { title, items } = $props();
</script>

{#if items.length}
  <section class="shelf" aria-label={title}>
    <h2>{title}</h2>
    <div class="row">{#each items as v (v.id)}<VideoCard video={v} />{/each}</div>
  </section>
{/if}

<style>
  .shelf { margin-bottom: var(--sp-6); padding-bottom: var(--sp-5); border-bottom: 1px solid var(--border); }
  h2 { font-size: var(--fs-lg); margin-bottom: var(--sp-4); }
  .row {
    display: grid; grid-auto-flow: column; grid-auto-columns: minmax(260px, calc((100% - 3 * var(--sp-4)) / 4));
    gap: var(--sp-4); overflow-x: auto; scrollbar-width: thin; padding-bottom: var(--sp-2);
  }
  @media (max-width: 655px) { .row { grid-auto-columns: 75%; } }
</style>
