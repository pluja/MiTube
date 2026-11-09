<!-- Chapters from description lines like "0:00 Arrival"; follows playback. -->
<script>
  import { chapters, duration } from '../lib/format.js';
  import { player, seekTo } from '../lib/player.svelte.js';

  let { video } = $props();
  const list = $derived(chapters(video.description));
  const current = $derived(player.video?.id === video.id ? list.findLastIndex((c) => c.t <= player.time) : -1);
</script>

{#if list.length}
  <section class="chapters" aria-label="Chapters">
    <h2>Chapters</h2>
    <ol>
      {#each list as c, i}
        <li>
          <button type="button" class:current={i === current} onclick={() => seekTo(c.t)}>
            <span class="t">{duration(c.t) || '0:00'}</span>{c.title}
          </button>
        </li>
      {/each}
    </ol>
  </section>
{/if}

<style>
  .chapters { margin-top: var(--sp-4); }
  h2 { font-size: var(--fs-md); margin-bottom: var(--sp-2); }
  ol { list-style: none; margin: 0; padding: 0; display: flex; gap: var(--sp-2); overflow-x: auto; scrollbar-width: thin; padding-bottom: var(--sp-2); }
  button {
    display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-width: 140px; max-width: 220px;
    padding: var(--sp-2) var(--sp-3); border: 1px solid var(--border); border-radius: var(--r-sm);
    background: none; cursor: pointer; text-align: left; font-size: var(--fs-sm);
  }
  button:hover { background: var(--surface); }
  .current { border-color: var(--text); background: var(--surface); }
  .t { color: var(--focus); font-size: var(--fs-xs); font-weight: var(--fw-medium); }
</style>
