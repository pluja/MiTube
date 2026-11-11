<!-- trigger: snippet receiving { toggle, open } -->
<script>
  let { trigger, children, align = 'right' } = $props();
  let open = $state(false);
  let wrap = $state();
  let menu = $state();
  const toggle = () => (open = !open);
  const items = () => [...menu.querySelectorAll('[role=menuitem]')];

  function outside(e) {
    if (open && !wrap.contains(e.target)) open = false;
  }

  // The keyboard opens the menu on its first item, moves with the arrows, and Escape gives focus back.
  $effect(() => {
    if (open) items()[0]?.focus();
  });

  function key(e) {
    if (!open) return;
    if (e.key === 'Escape') {
      open = false;
      wrap.querySelector('button, a')?.focus();
      return;
    }
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (step && menu.contains(e.target)) {
      e.preventDefault();
      const all = items();
      all[(all.indexOf(document.activeElement) + step + all.length) % all.length].focus();
    }
  }
</script>

<svelte:window onclick={outside} onkeydown={key} />

<div class="wrap" bind:this={wrap}>
  {@render trigger({ toggle, open })}
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="menu {align}" role="menu" tabindex="-1" bind:this={menu} onclick={() => (open = false)}>{@render children()}</div>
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
