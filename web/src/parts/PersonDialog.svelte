<!-- Edit a person's profile: photo, bio, birthday; admins also link an account. -->
<script>
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import TextField from '../ui/TextField.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import { api } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { libraryChanged } from '../lib/store.svelte.js';

  let { open = $bindable(false), person, onsaved } = $props();
  let bio = $state('');
  let birthday = $state('');
  let account = $state('');
  let accounts = $state([]);
  let error = $state('');
  let picker = $state();

  $effect(() => {
    if (!open) return;
    bio = person.bio ?? ''; birthday = person.birthday ?? ''; account = person.accountId ?? ''; error = '';
    if (isAdmin()) api.users().then((us) => (accounts = us)).catch(() => {});
  });

  async function done(p) {
    libraryChanged();
    onsaved?.(p);
  }

  async function photo(file) {
    if (!file) return;
    try { await done(await api.setPhoto(person.name, file)); } catch (e) { error = e.message; }
  }

  async function save(e) {
    e?.preventDefault();
    try {
      let p = await api.setProfile(person.name, { bio, birthday });
      if (isAdmin() && account !== (person.accountId ?? '')) p = await api.linkPerson(person.name, account);
      await done(p);
      open = false;
    } catch (err) {
      error = err.message;
    }
  }
</script>

<Dialog bind:open title="Edit {person.name}">
  <form id="person-form" onsubmit={save}>
    <div class="photo">
      <Avatar name={person.name} photo={person.photo} size={88} />
      <Button icon="image" onclick={() => picker.click()}>{person.photo ? 'Change photo' : 'Add a photo'}</Button>
      <input bind:this={picker} type="file" accept="image/*" hidden onchange={(e) => { photo(e.target.files[0]); e.target.value = ''; }} />
    </div>
    <TextField label="About" bind:value={bio} multiline maxlength="1000" placeholder="A few words: favourite things, nicknames, who they are to the family." />
    <TextField label="Birthday (optional)" type="date" bind:value={birthday} hint="Shows their age in each video." error={error} />
    {#if isAdmin()}
      <SelectField label="Family account" bind:value={account} options={[
        { value: '', label: 'Not linked' },
        ...accounts.map((u) => ({ value: u.id, label: u.name })),
      ]} />
      <p class="hint">Linking shows this photo next to their comments, and lets them edit this profile themselves.</p>
    {/if}
  </form>
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    <Button variant="filled" type="submit" form="person-form">Save</Button>
  {/snippet}
</Dialog>

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
  .photo { display: flex; align-items: center; gap: var(--sp-4); }
  .hint { color: var(--text-2); font-size: var(--fs-xs); margin-top: calc(var(--sp-3) * -1); }
</style>
