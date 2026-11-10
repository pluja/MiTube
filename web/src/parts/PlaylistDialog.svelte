<script>
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import TextField from '../ui/TextField.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import { untrack } from 'svelte';
  import { isAdmin } from '../lib/session.svelte.js';

  // canChangeVisibility: only the owner decides who sees their playlist.
  let { open = $bindable(false), title: heading = 'New playlist', initial = {}, submitLabel = 'Create',
    canChangeVisibility = true, onsubmit } = $props();
  let fields = $state({ title: '', description: '', visibility: 'private' });
  let error = $state('');
  let busy = $state(false);

  const options = [
    { value: 'private', label: 'Private: only you' },
    { value: 'family', label: 'Family: everyone signed in' },
  ];

  // Filled in when the dialog opens: the playlist behind it is refreshed
  // when anything in the library changes, which mustn't wipe what's typed.
  $effect(() => {
    if (!open) return;
    untrack(() => {
      fields = {
        title: initial.title ?? '', description: initial.description ?? '',
        visibility: initial.visibility ?? (isAdmin() ? 'family' : 'private'),
      };
      error = '';
    });
  });

  async function submit(e) {
    e?.preventDefault();
    if (busy) return;
    busy = true;
    try {
      await onsubmit({ ...fields });
      open = false;
    } catch (err) {
      error = err.message;
    }
    busy = false;
  }
</script>

<Dialog bind:open title={heading}>
  <form id="playlist-form" onsubmit={submit}>
    <TextField label="Name" bind:value={fields.title} placeholder="e.g. Summer 2026" maxlength="100" required autofocus {error} />
    <TextField label="Description (optional)" bind:value={fields.description} multiline maxlength="2000" />
    {#if canChangeVisibility}<SelectField label="Who can see it" bind:value={fields.visibility} {options} />{/if}
  </form>
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    <Button variant="filled" type="submit" form="playlist-form" disabled={busy}>{submitLabel}</Button>
  {/snippet}
</Dialog>

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
</style>
