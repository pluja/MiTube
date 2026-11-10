<!--
  One row of a settings-style list (put rows in a <ul class="rows">… or any
  list): something leading, a title with a muted line under it, then
  trailing badges and buttons.
  icon: leading icon in a circle (or pass the `lead` snippet, e.g. an Avatar)
  title, meta: snippets; children: trailing content
  dim: faded (expired, switched off)
-->
<script>
  import Icon from './Icon.svelte';
  let { icon, lead, title, meta, dim = false, children } = $props();
</script>

<li class="row" class:dim>
  {#if lead}{@render lead()}{:else if icon}<span class="icon"><Icon name={icon} /></span>{/if}
  <div class="text">
    <div class="title">{@render title()}</div>
    {#if meta}<div class="meta">{@render meta()}</div>{/if}
  </div>
  {@render children?.()}
</li>

<style>
  .row { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3) 0; border-bottom: 1px solid var(--border); }
  .row:last-child { border-bottom: 0; }
  .dim { opacity: 0.6; }
  .icon { display: grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; background: var(--surface); flex: none; }
  .text { flex: 1; min-width: 0; }
  .title { font-weight: var(--fw-medium); overflow-wrap: anywhere; }
  .title :global(a:hover) { text-decoration: underline; }
  .meta { color: var(--text-2); font-size: var(--fs-xs); }
  @media (max-width: 655px) {
    .row { flex-wrap: wrap; }
    .row :global(.badge) { order: 3; margin-left: 52px; }
  }
</style>
