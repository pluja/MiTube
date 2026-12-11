<!--
  Native <dialog> gives focus trapping and Esc for free.
  size: normal | wide (for grids to work through)
-->
<script module>
  // While one is open, the rest of the page is out of reach, toasts too.
  export const modals = $state({ open: 0 });
</script>

<script>
  import { untrack } from 'svelte';

  let { open = $bindable(false), title, size = 'normal', children, actions, onclose } = $props();
  let el = $state();

  $effect(() => {
    if (!el) return;
    if (open && !el.open) el.showModal();
    else if (!open && el.open) el.close();
  });

  $effect(() => {
    if (!open) return;
    untrack(() => modals.open++);
    return () => modals.open--;
  });
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog class={size} bind:this={el} onclose={() => { open = false; onclose?.(); }} onclick={(e) => e.target === el && el.close()} aria-label={title}>
  {#if open}
    <div class="inner">
      <h2>{title}</h2>
      <div class="body">{@render children()}</div>
      {#if actions}<div class="actions">{@render actions()}</div>{/if}
    </div>
  {/if}
</dialog>

<style>
  dialog {
    width: min(480px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); padding: 0;
    border: 0; border-radius: var(--r-md); background: var(--bg); color: var(--text); box-shadow: var(--shadow);
  }
  dialog.wide { width: min(1040px, calc(100vw - 32px)); }
  dialog::backdrop { background: var(--scrim); }
  .inner { padding: var(--sp-5); display: flex; flex-direction: column; gap: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  .body { display: flex; flex-direction: column; gap: var(--sp-4); }
  .actions { display: flex; justify-content: flex-end; gap: var(--sp-2); }
</style>
