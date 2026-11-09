<!-- Horizontally scrolling chip row that sticks under the top bar. -->
<script>
  let { children } = $props();
</script>

<nav class="chipbar">{@render children()}</nav>

<style>
  .chipbar {
    position: sticky; top: var(--topbar-h); z-index: 5;
    display: flex; gap: var(--sp-3); overflow-x: auto;
    padding: var(--sp-3) 0; margin-bottom: var(--sp-2);
    background: var(--bg-overlay); scrollbar-width: none;
  }
  .chipbar::-webkit-scrollbar { display: none; }
</style>
