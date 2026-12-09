<!--
  How a batch of background work is going, or how the last one went.
  batch: { total, done, failed: [{ id, title, error }], working: { id, title }, left }
  running: whether it is still going. done: the past tense for the work ("transcribed").
-->
<script>
  import ProgressBar from '../ui/ProgressBar.svelte';
  import { editUrl } from '../lib/router.svelte.js';
  import { plural, roughly } from '../lib/format.js';

  let { batch, running, done } = $props();
  const failed = $derived(batch?.failed ?? []);
  const finished = $derived(batch ? batch.done + failed.length : 0);
  const few = 5;
  let showAll = $state(false);
  const listed = $derived(showAll ? failed : failed.slice(0, few));
</script>

{#if batch?.total}
  <div class="job">
    {#if running}
      <ProgressBar value={finished / batch.total} label="{finished} of {batch.total}" />
      <p>
        <b>{batch.done} of {plural(batch.total, 'video')} {done}</b>{#if failed.length}<span class="bad"> · {failed.length} failed</span>{/if}
        {#if batch.left}<span> · about {roughly(batch.left)} left</span>{/if}
      </p>
      {#if batch.working}<p class="now">Now: <a href={editUrl(batch.working.id)}>{batch.working.title}</a></p>{/if}
    {:else}
      <p><b>Last run: {plural(batch.done, 'video')} {done}</b>{#if failed.length}<span class="bad">, {failed.length} failed</span>{/if}</p>
    {/if}
    {#if failed.length}
      <ul>
        {#each listed as f (f.id)}
          <li><a href={editUrl(f.id)}>{f.title}</a> <span class="error" title={f.error}>{f.error}</span></li>
        {/each}
      </ul>
      {#if failed.length > few}
        <button type="button" class="more" onclick={() => (showAll = !showAll)}>{showAll ? 'Show fewer' : `Show all ${failed.length} that failed`}</button>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .job { display: flex; flex-direction: column; gap: var(--sp-2); max-width: 720px; font-size: var(--fs-sm); }
  p { color: var(--text-2); }
  b { color: var(--text); font-weight: var(--fw-medium); }
  .bad { color: var(--text); }
  .now a, li a { color: var(--text); }
  .now a:hover, li a:hover { text-decoration: underline; }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-1); }
  li { display: flex; gap: var(--sp-2); min-width: 0; }
  li a { flex: none; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: var(--fw-medium); }
  .error { color: var(--text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .more { align-self: flex-start; padding: 0; border: 0; background: none; color: var(--focus); font: inherit; font-weight: var(--fw-medium); cursor: pointer; }
</style>
