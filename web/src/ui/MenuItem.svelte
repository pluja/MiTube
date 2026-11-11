<script>
  import Icon from './Icon.svelte';
  let { icon, href, children, ...rest } = $props();
</script>

<svelte:element this={href ? 'a' : 'button'} {href} type={href ? undefined : 'button'} class="item" role="menuitem" {...rest}>
  {#if icon}<Icon name={icon} />{/if}
  <span>{@render children()}</span>
</svelte:element>

<style>
  .item {
    display: flex; align-items: center; gap: var(--sp-4); width: 100%; height: 40px; padding: 0 var(--sp-4);
    border: 0; background: none; cursor: pointer; text-align: left; font-size: var(--fs-sm); white-space: nowrap;
  }
  .item:hover { background: var(--surface); }
</style>
