<!--
  Also sets the browser tab title (docTitle overrides title).
  Omit `title` while it's loading: a placeholder stands in for it.
  width: narrow | normal | wide
-->
<script>
  import { setTitle } from '../lib/router.svelte.js';
  let { title, docTitle, width = 'normal', subtitle, actions, children } = $props();
  $effect(() => setTitle(docTitle ?? title));
</script>

<div class="page {width}">
  <header>
    <div>
      {#if title == null}<div class="skeleton title" aria-hidden="true"></div>{:else}<h1>{title}</h1>{/if}
      {@render subtitle?.()}
    </div>
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </header>
  {@render children()}
</div>

<style>
  .page {
    max-width: var(--width); margin: 0 auto; padding: var(--sp-5) var(--gutter) var(--sp-6);
    display: flex; flex-direction: column; gap: var(--sp-5);
  }
  .narrow { --width: 880px; }
  .normal { --width: 1100px; }
  .wide { --width: 1200px; }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-3); flex-wrap: wrap; }
  h1 { font-size: var(--fs-2xl); }
  .title { width: min(360px, 60vw); height: 1.4em; font-size: var(--fs-2xl); }
  .actions { display: flex; gap: var(--sp-2); }
</style>
