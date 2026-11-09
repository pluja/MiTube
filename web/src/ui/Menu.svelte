<!--
  Dropdown menu. `trigger` is a snippet receiving { toggle, open }.
  Put <MenuItem> children inside; the menu closes after a click.
-->
<script>
  let { trigger, children, align = 'right' } = $props();
  let open = $state(false);
  let wrap = $state();
  const toggle = () => (open = !open);

  function outside(e) {
    if (open && !wrap.contains(e.target)) open = false;
  }
</script>

<svelte:window onclick={outside} onkeydown={(e) => e.key === 'Escape' && (open = false)} />

<div class="wrap" bind:this={wrap}>
  {@render trigger({ toggle, open })}
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="menu {align}" role="menu" tabindex="-1" onclick={() => (open = false)}>{@render children()}</div>
  {/if}
</div>

<style>
  .wrap { position: relative; }
  .menu {
    position: absolute; top: calc(100% + 4px); z-index: 120; min-width: 220px; padding: var(--sp-2) 0;
    border-radius: var(--r-md); background: var(--bg); box-shadow: var(--shadow), 0 0 0 1px var(--border);
  }
  .right { right: 0; }
  .left { left: 0; }
</style>
