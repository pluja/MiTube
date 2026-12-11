<!--
  Renames someone everywhere or, with mode "merge", makes them one person
  with someone else. ondone(person) gets whom they are now.
-->
<script module>
  // Renames that stopped part way, by the name renamed in lower case, while
  // the app is open: reopened, the dialog still offers to finish them.
  const unfinishedRenames = new Map();
</script>

<script>
  import { untrack } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import TextField from '../ui/TextField.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import { api } from '../lib/api.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { mergeTargets } from '../lib/people.js';
  import { libraryChanged, store } from '../lib/store.svelte.js';

  let { open = $bindable(false), name, mode = 'rename', ondone } = $props();
  let newName = $state('');
  let target = $state('');
  let taken = $state(''); // a new name that's someone else's: merging into them is offered instead
  let unfinished = $state(''); // a new name the rename stopped part way to: trying again merges in what's left
  let error = $state('');
  let busy = $state(false);

  const typed = $derived(newName.trim());
  const targets = $derived(mergeTargets(store.people, name));

  $effect(() => {
    if (!open) return;
    untrack(() => {
      unfinished = unfinishedRenames.get(name.toLowerCase()) ?? '';
      newName = unfinished || name; target = unfinished; taken = '';
      error = unfinished ? `Last time, it stopped part way to ${unfinished}: try again to finish.` : '';
    });
  });

  async function save(to, merge) {
    busy = true;
    error = '';
    try {
      const person = await api.renamePerson(name, to, { merge });
      unfinishedRenames.delete(name.toLowerCase());
      libraryChanged();
      open = false;
      ondone?.(person);
    } catch (e) {
      error = e.message;
      if (e.status === 409) taken = to;
      if (e.status >= 500) {
        unfinished = to;
        unfinishedRenames.set(name.toLowerCase(), to);
      } else if (e.status >= 400) { // finished by someone else, say, or a new name tried instead
        unfinished = '';
        unfinishedRenames.delete(name.toLowerCase());
      }
    }
    busy = false;
  }

  function rename(e) {
    e.preventDefault();
    // Their own name too: it makes other ways it's written ("maya") the same.
    if (busy || !typed) return;
    save(typed, typed === unfinished);
  }

  async function merge(into) {
    if (busy || !into) return;
    const confirmed = await confirmDialog({
      title: `Merge ${name} into ${into}?`,
      message: `${name}’s videos and faces get the name ${into}, and ${name} is no longer listed. ${into}’s profile stays as it is, and takes from ${name}’s only what it lacks: photo, bio, birthday or account.\n\nThis can’t simply be undone.`,
      confirmLabel: 'Merge',
      danger: true,
    });
    if (confirmed) await save(into, true);
  }
</script>

<Dialog bind:open title={mode === 'merge' ? `Merge ${name} into…` : `Rename ${name}`}>
  {#if mode === 'merge'}
    <SelectField label="The same person as" bind:value={target} options={targets} />
    <p class="hint">For one person with two names, such as a typo. Everything of {name}’s gets the name you pick.</p>
  {:else}
    <form id="rename-form" onsubmit={rename}>
      <TextField label="New name" bind:value={newName} maxlength="40" autofocus
        hint="It changes on every video they’re in or filmed, on their faces and on their profile." />
    </form>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    {#if mode === 'merge'}
      <Button variant="danger" disabled={busy || !target} onclick={() => merge(target)}>Merge…</Button>
    {:else if taken && taken === typed}
      <Button variant="danger" disabled={busy} onclick={() => merge(taken)}>Merge into {taken}…</Button>
    {:else}
      <Button variant="filled" type="submit" form="rename-form" disabled={busy || !typed}>
        {unfinished && unfinished === typed ? 'Try again' : 'Rename'}
      </Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .error { color: var(--brand); font-size: var(--fs-sm); }
  .hint { color: var(--text-2); font-size: var(--fs-xs); margin-top: calc(var(--sp-3) * -1); }
</style>
