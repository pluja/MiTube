<!-- Name and describe a playlist: used for "New playlist" and "Edit". -->
<script>
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import TextField from '../ui/TextField.svelte';

  let { open = $bindable(false), title: heading = 'New playlist', initial = {}, submitLabel = 'Create', onsubmit } = $props();
  let title = $state('');
  let description = $state('');
  let error = $state('');

  $effect(() => {
    if (open) { title = initial.title ?? ''; description = initial.description ?? ''; error = ''; }
  });

  async function submit(e) {
    e?.preventDefault();
    try {
      await onsubmit(title, description);
      open = false;
    } catch (err) {
      error = err.message;
    }
  }
</script>

<Dialog bind:open title={heading}>
  <form id="playlist-form" onsubmit={submit}>
    <TextField label="Name" bind:value={title} placeholder="e.g. Summer 2026" maxlength="100" required autofocus {error} />
    <TextField label="Description (optional)" bind:value={description} multiline maxlength="2000" />
  </form>
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    <Button variant="filled" type="submit" form="playlist-form">{submitLabel}</Button>
  {/snippet}
</Dialog>

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
</style>
