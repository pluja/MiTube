<!--
  Videos a task run has something to say about, behind a disclosure: each
  links to its edit page, with that line.
  videos: [{ id, title, text }], the first `count`; children: shown above
  them; after(video): a snippet shown after one.
-->
<script>
  import { editUrl } from '../lib/router.svelte.js';

  let { summary, videos, count = videos.length, children, after } = $props();
  const unlisted = $derived(count - videos.length);
</script>

{#if count}
  <details>
    <summary>{summary}</summary>
    {@render children?.()}
    <ul>
      {#each videos as v (v.id)}
        <li>
          {#if v.title}<a href={editUrl(v.id)}>{v.title}</a>{:else}<span class="gone">{v.id} (no longer in the library)</span>{/if}
          <span class="text" title={v.text}>{v.text}</span>
          {@render after?.(v)}
        </li>
      {/each}
    </ul>
    {#if unlisted > 0}<p>…and {unlisted} more.</p>{/if}
  </details>
{/if}

<style>
  details { margin-top: var(--sp-1); }
  summary { width: fit-content; color: var(--focus); font-weight: var(--fw-medium); cursor: pointer; }
  ul { margin: var(--sp-2) 0 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-2); }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); }
  a { color: var(--text); font-weight: var(--fw-medium); }
  a:hover { text-decoration: underline; }
  .gone { color: var(--text); }
  .text { overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
  p { margin-top: var(--sp-1); }
</style>
