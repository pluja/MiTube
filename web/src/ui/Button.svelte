<!--
  variant: tonal (default) | filled | ghost | brand | danger (destroys something)
  size: sm | md | lg
  pressed: toggle state; sets aria-pressed.
  Without children it becomes a round icon button; pass `label` for a11y.
-->
<script>
  import Icon from './Icon.svelte';
  let { variant = 'tonal', size = 'md', icon, label, href, active = false, pressed, children, ...rest } = $props();
</script>

<svelte:element
  this={href ? 'a' : 'button'}
  {href}
  type={href ? undefined : 'button'}
  class="btn {variant} {size}"
  class:round={!children}
  class:has-icon={icon && children}
  class:active
  class:pressed
  aria-pressed={pressed}
  aria-label={label}
  title={label}
  {...rest}
>
  {#if icon}<Icon name={icon} size={size === 'sm' ? 20 : 24} />{/if}
  {#if children}<span>{@render children()}</span>{/if}
</svelte:element>

<style>
  .btn {
    display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    height: 36px; padding: 0 var(--sp-4);
    border: 0; border-radius: var(--r-pill);
    background: transparent; cursor: pointer; user-select: none;
    font-size: var(--fs-sm); font-weight: var(--fw-medium); white-space: nowrap;
    transition: background var(--dur) var(--ease), opacity var(--dur);
  }
  .btn.sm { height: 32px; padding: 0 var(--sp-3); }
  .btn.lg { height: 44px; }
  .btn.has-icon { padding-left: var(--sp-3); }
  .btn.round { width: 40px; height: 40px; padding: 0; }
  .btn.round.sm { width: 32px; height: 32px; }

  .tonal { background: var(--surface); }
  .tonal:hover, .ghost:hover { background: var(--surface-hover); }
  .tonal:active, .ghost:active, .active { background: var(--surface-active); }
  .filled { background: var(--text); color: var(--bg); }
  .filled:hover { opacity: 0.85; }
  .brand { background: var(--brand); color: #fff; }
  .brand:hover { opacity: 0.9; }
  .danger { background: var(--danger); color: var(--on-danger); }
  .danger:hover { opacity: 0.9; }
  .pressed :global(svg) { color: var(--brand); }
  .btn:disabled { opacity: 0.4; pointer-events: none; }
</style>
