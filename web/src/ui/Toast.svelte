<script>
  import { toast } from '../lib/toast.svelte.js';

  function run() {
    const a = toast.action;
    toast.message = '';
    toast.action = null;
    a.run();
  }
</script>

<div class="toast" class:show={toast.message} role="status" aria-live="polite">
  {toast.message}
  {#if toast.message && toast.action}<button type="button" onclick={run}>{toast.action.label}</button>{/if}
</div>

<style>
  .toast {
    position: fixed; left: var(--sp-4); bottom: var(--sp-4); z-index: 300;
    display: flex; align-items: center; gap: var(--sp-4);
    padding: 14px var(--sp-4); border-radius: var(--r-sm);
    background: var(--text); color: var(--bg); font-size: var(--fs-sm);
    transform: translateY(150%); opacity: 0; pointer-events: none;
    transition: transform 200ms var(--ease), opacity 200ms;
  }
  .show { transform: none; opacity: 1; pointer-events: auto; }
  button { margin: -8px -8px -8px 0; padding: 8px; border: 0; background: none; color: var(--brand-2); font-weight: var(--fw-bold); cursor: pointer; }
</style>
