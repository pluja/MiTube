<script>
  let { selected = false, href, tag = href ? 'a' : 'button', children, ...rest } = $props();
</script>

<svelte:element
  this={tag}
  {href}
  type={tag === 'button' ? 'button' : undefined}
  class="chip"
  class:selected
  aria-current={selected && tag === 'a' ? 'true' : undefined}
  aria-pressed={tag === 'button' && !rest.role ? selected : undefined}
  {...rest}
>
  {@render children()}
</svelte:element>

<style>
  .chip {
    position: relative; display: inline-flex; align-items: center; flex: none;
    height: 32px; padding: 0 var(--sp-3);
    border: 0; border-radius: var(--r-sm);
    background: var(--surface); cursor: pointer;
    font-size: var(--fs-sm); font-weight: var(--fw-medium); white-space: nowrap;
    transition: background var(--dur) var(--ease);
  }
  .chip:hover { background: var(--surface-hover); }
  .chip.selected { background: var(--text); color: var(--bg); }
  .chip:has(:global(:focus-visible)) { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
