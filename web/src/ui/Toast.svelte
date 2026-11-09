<script>
  import { toast } from '../lib/toast.svelte.js';
</script>

<div class="toast" class:show={toast.message} role="status" aria-live="polite">{toast.message}</div>

<style>
  .toast {
    position: fixed; left: var(--sp-4); bottom: var(--sp-4); z-index: 300;
    padding: 14px var(--sp-4); border-radius: var(--r-sm);
    background: var(--text); color: var(--bg); font-size: var(--fs-sm);
    transform: translateY(150%); opacity: 0; pointer-events: none;
    transition: transform 200ms var(--ease), opacity 200ms;
  }
  .show { transform: none; opacity: 1; }
</style>
