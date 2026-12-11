<!--
  The one toast (lib/toast). An error stays until it's dismissed; any other
  waits while it's hovered or focused, and while a modal dialog keeps it out
  of reach, then goes by itself. Ctrl/Cmd+Z runs its Undo from anywhere but
  a text field, which has its own.
-->
<script>
  import Icon from './Icon.svelte';
  import { modals } from './Dialog.svelte';
  import { toast, dismissToast, runToastAction } from '../lib/toast.svelte.js';

  const showMs = { plain: 4000, withAction: 8000 };
  let el = $state();
  let hovered = $state(false);
  let focused = $state(false);
  let focusBefore = null; // where focus was before it came in, to hand it back
  const isError = $derived(toast.tone === 'error');
  const undo = $derived(toast.action?.label === 'Undo' ? toast.action : null);

  $effect(() => {
    toast.shown;
    if (!toast.message || isError || hovered || focused || modals.open) return;
    const timer = setTimeout(dismissToast, toast.action ? showMs.withAction : showMs.plain);
    return () => clearTimeout(timer);
  });

  $effect(() => {
    if (!toast.message) hovered = focused = false;
  });

  function leave(end) {
    const hadFocus = el.contains(document.activeElement);
    end();
    if (hadFocus && focusBefore?.isConnected) focusBefore.focus();
  }

  function onfocusin(e) {
    focused = true;
    if (!el.contains(e.relatedTarget)) focusBefore = e.relatedTarget;
  }

  function onfocusout(e) {
    if (!el.contains(e.relatedTarget)) focused = false;
  }

  function undoByKey(e) {
    if (!undo || modals.open || e.defaultPrevented) return;
    if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'z') return;
    if (e.target.closest?.('input, textarea, select, [contenteditable]')) return;
    e.preventDefault();
    runToastAction();
  }
</script>

<svelte:window onkeydown={undoByKey} />

<div class="toast" class:show={toast.message} class:error={isError} bind:this={el} role="region" aria-label="Notifications"
  onpointerenter={() => (hovered = true)} onpointerleave={() => (hovered = false)} {onfocusin} {onfocusout}>
  {#if isError}<Icon name="warning" size={20} />{/if}
  <div class="text">
    <p role="status">{isError ? '' : toast.message}</p>
    <p role="alert">{isError ? toast.message : ''}</p>
  </div>
  {#if toast.message && toast.action}
    <button type="button" class="action" onclick={() => leave(runToastAction)}
      aria-keyshortcuts={undo ? 'Control+Z Meta+Z' : undefined} title={undo ? 'Undo (Ctrl+Z)' : undefined}>{toast.action.label}</button>
  {/if}
  {#if toast.message}
    <button type="button" class="close" aria-label="Dismiss" title="Dismiss" onclick={() => leave(dismissToast)}><Icon name="close" size={18} /></button>
  {/if}
</div>

<style>
  .toast {
    position: fixed; left: calc(var(--sp-4) + var(--safe-left)); bottom: calc(var(--sp-4) + var(--safe-bottom)); z-index: 300;
    display: flex; align-items: center; gap: var(--sp-2); max-width: min(560px, calc(100vw - 2 * var(--sp-4)));
    padding: 6px 6px 6px var(--sp-4); border-radius: var(--r-sm);
    background: var(--text); color: var(--bg); font-size: var(--fs-sm);
    transform: translateY(150%); opacity: 0; pointer-events: none;
    transition: transform 200ms var(--ease), opacity 200ms;
  }
  .show { transform: none; opacity: 1; pointer-events: auto; }
  .error { background: var(--danger); color: var(--on-danger); }
  .text { flex: 1; min-width: 0; padding: 8px 0; overflow-wrap: anywhere; }
  button { flex: none; border: 0; background: none; color: inherit; cursor: pointer; }
  .action { padding: 8px; color: var(--brand-2); font-weight: var(--fw-bold); }
  .close { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border-radius: 50%; opacity: 0.8; }
  .close:hover { opacity: 1; }
  /* On phones, above the mini-player */
  @media (max-width: 655px) {
    .toast { left: calc(var(--sp-2) + var(--safe-left)); right: calc(var(--sp-2) + var(--safe-right)); max-width: none; bottom: calc(var(--sp-2) + 72px + var(--safe-bottom)); }
  }
</style>
