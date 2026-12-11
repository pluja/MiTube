<!--
  The question lib/confirm asks; rendered once, in App. Closed with the
  dialog's close(), which hands focus back to what asked, then answered.
-->
<script>
  import Dialog from './Dialog.svelte';
  import Button from './Button.svelte';
  import { confirmation, answerConfirmation } from '../lib/confirm.svelte.js';

  let open = $state(false);
  let shown = $state(null); // the request on screen, kept while the dialog closes
  let confirmed = false;

  $effect(() => {
    if (!confirmation.request) return;
    shown = confirmation.request;
    confirmed = false;
    open = true;
  });

  function choose(answer) {
    confirmed = answer;
    open = false;
  }
</script>

<Dialog bind:open title={shown?.title} onclose={() => answerConfirmation(confirmed)}>
  {#if shown.message}<p class="message">{shown.message}</p>{/if}
  {#snippet actions()}
    <Button variant="ghost" onclick={() => choose(false)}>{shown.cancelLabel}</Button>
    <Button variant={shown.danger ? 'danger' : 'filled'} onclick={() => choose(true)}>{shown.confirmLabel}</Button>
  {/snippet}
</Dialog>

<style>
  .message { color: var(--text-2); white-space: pre-line; }
</style>
