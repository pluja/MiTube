<!--
  The videos a task run failed on, behind a disclosure: each links to its
  edit page, with what went wrong. The server lists the first 50.
-->
<script>
  import { editUrl } from '../lib/router.svelte.js';

  let { run } = $props();
  const unlisted = $derived(run.failedCount - run.failed.length);
</script>

{#if run.failedCount}
  <details>
    <summary>Which {run.failedCount === 1 ? 'video' : `${run.failedCount} videos`} failed</summary>
    <ul>
      {#each run.failed as f (f.id)}
        <li>
          {#if f.title}<a href={editUrl(f.id)}>{f.title}</a>{:else}<span class="gone">{f.id} (no longer in the library)</span>{/if}
          <span class="error" title={f.error}>{f.error}</span>
        </li>
      {/each}
    </ul>
    {#if unlisted > 0}<p>…and {unlisted} more.</p>{/if}
  </details>
{/if}

<style>
  details { margin-top: var(--sp-1); }
  summary { width: fit-content; color: var(--focus); font-weight: var(--fw-medium); cursor: pointer; }
  ul { margin: var(--sp-2) 0 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-1); }
  li { display: flex; flex-wrap: wrap; gap: 0 var(--sp-2); }
  a { color: var(--text); font-weight: var(--fw-medium); }
  a:hover { text-decoration: underline; }
  .gone { color: var(--text); }
  .error { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  p { margin-top: var(--sp-1); }
</style>
