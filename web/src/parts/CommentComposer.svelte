<script>
  import { untrack } from 'svelte';
  import Avatar from '../ui/Avatar.svelte';
  import Button from '../ui/Button.svelte';
  import { session } from '../lib/session.svelte.js';

  let { placeholder = 'Add a comment…', initial = '', submitLabel = 'Comment', small = false, autofocus = false, onsubmit, oncancel } = $props();

  // Seeded once from props on purpose (the composer then owns its text).
  let text = $state(untrack(() => initial));
  let active = $state(untrack(() => autofocus || !!initial));
  let busy = $state(false);
  let el = $state();

  $effect(() => { if (autofocus) el?.focus(); });

  async function submit() {
    if (!text.trim() || busy) return;
    busy = true;
    try {
      await onsubmit(text.trim());
      text = '';
      active = false;
    } catch {}
    busy = false;
  }

  function cancel() {
    text = untrack(() => initial);
    active = false;
    oncancel?.();
  }

  function onkey(e) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) submit();
    if (e.key === 'Escape') cancel();
  }
</script>

<div class="composer" class:small>
  <Avatar name={session.user?.name} accountId={session.user?.id} size={small ? 24 : 40} />
  <div class="main">
    <textarea bind:this={el} bind:value={text} {placeholder} rows="1" maxlength="5000"
      onfocus={() => (active = true)} onkeydown={onkey}></textarea>
    {#if active}
      <div class="actions">
        <Button variant="ghost" onclick={cancel}>Cancel</Button>
        <Button variant="brand" onclick={submit} disabled={!text.trim() || busy}>{submitLabel}</Button>
      </div>
    {/if}
  </div>
</div>

<style>
  .composer { display: flex; gap: var(--sp-4); align-items: flex-start; }
  .small { gap: var(--sp-3); }
  .main { flex: 1; min-width: 0; }
  textarea {
    width: 100%; min-height: 28px; padding: 4px 0; resize: none; field-sizing: content; max-height: 40vh;
    border: 0; border-bottom: 1px solid var(--border-strong); background: transparent; outline: none; font-size: var(--fs-sm);
  }
  textarea:focus { border-bottom: 2px solid var(--text); }
  .actions { display: flex; justify-content: flex-end; gap: var(--sp-2); margin-top: var(--sp-2); }
</style>
