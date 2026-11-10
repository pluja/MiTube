<!--
  A source video waiting for review: thumbnail (click to preview), where it
  came from, and Publish · Hide · Import. With `hidden`, just "Put back".
  ondecide(video, decision) and onimport(video) do the work.
-->
<script>
  import Thumbnail from '../ui/Thumbnail.svelte';
  import Button from '../ui/Button.svelte';
  import { fullDate } from '../lib/format.js';

  let { video, hidden = false, busy = false, onpreview, ondecide, onimport } = $props();
</script>

<article class="card">
  <button class="thumb" type="button" onclick={() => onpreview(video)} aria-label="Preview {video.title}">
    <Thumbnail {video} />
  </button>
  <h3 title={video.title}>{video.title}</h3>
  <p class="meta" title={video.path}>{video.path}</p>
  <p class="meta">{fullDate(video.date)}</p>
  <div class="actions">
    {#if hidden}
      <Button size="sm" icon="refresh" disabled={busy} onclick={() => ondecide(video, '')}>Put back</Button>
    {:else}
      <Button size="sm" variant="filled" disabled={busy} onclick={() => ondecide(video, 'published')}>Publish</Button>
      <Button size="sm" disabled={busy} onclick={() => ondecide(video, 'hidden')}>Hide</Button>
      <Button size="sm" variant="ghost" icon="library" label="Import a copy into the library" disabled={busy} onclick={() => onimport(video)} />
    {/if}
  </div>
</article>

<style>
  .card { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .thumb { padding: 0; border: 0; background: none; cursor: pointer; margin-bottom: var(--sp-2); }
  h3 { font-size: var(--fs-sm); font-weight: var(--fw-bold); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meta { color: var(--text-2); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .actions { display: flex; gap: var(--sp-2); align-items: center; margin-top: var(--sp-2); }
</style>
