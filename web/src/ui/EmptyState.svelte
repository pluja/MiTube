<script>
  import Icon from './Icon.svelte';
  let { icon = 'library', title, children } = $props();
</script>

<div class="empty">
  <Icon name={icon} size={72} />
  <h2>{title}</h2>
  {#if children}<div class="body">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    display: flex; flex-direction: column; align-items: center; gap: var(--sp-3);
    max-width: 560px; margin: 10vh auto; padding: 0 var(--gutter); text-align: center; color: var(--text-2);
  }
  h2 { color: var(--text); font-size: var(--fs-lg); }
  .body { display: flex; flex-direction: column; align-items: center; gap: var(--sp-3); line-height: 1.6; }
  .body :global(pre) {
    text-align: left; background: var(--surface); color: var(--text);
    padding: var(--sp-3); border-radius: var(--r-sm); overflow-x: auto; font-size: var(--fs-xs);
  }
</style>
