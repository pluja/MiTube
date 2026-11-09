<script>
  let { selected = false, href, children, ...rest } = $props();
</script>

<svelte:element
  this={href ? 'a' : 'button'}
  {href}
  type={href ? undefined : 'button'}
  class="chip"
  class:selected
  aria-current={selected ? 'true' : undefined}
  {...rest}
>
  {@render children()}
</svelte:element>

<style>
  .chip {
    display: inline-flex; align-items: center; flex: none;
    height: 32px; padding: 0 var(--sp-3);
    border: 0; border-radius: var(--r-sm);
    background: var(--surface); cursor: pointer;
    font-size: var(--fs-sm); font-weight: var(--fw-medium); white-space: nowrap;
    transition: background var(--dur) var(--ease);
  }
  .chip:hover { background: var(--surface-hover); }
  .chip.selected { background: var(--text); color: var(--bg); }
</style>
