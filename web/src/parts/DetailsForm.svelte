<script>
  import TextField from '../ui/TextField.svelte';
  import TagInput from '../ui/TagInput.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import { store } from '../lib/store.svelte.js';
  import { datePattern } from '../lib/format.js';

  let { details = $bindable(), dateHint = '', titleHint = 'What happened?', ondatechange } = $props();
  const names = $derived(store.people.map((p) => p.name));
  const tags = $derived(store.facets.tags.map((t) => t.value));

  // Checked once the field is left, not while someone is still typing.
  const validDate = new RegExp(`^(?:${datePattern})$`, 'v');
  let dateLeft = $state(false);
  const dateError = $derived(dateLeft && details.date && !validDate.test(details.date.trim())
    ? 'Write it like 2009-08-02, or 1987-12, 1980 or 1975-1982 when unsure.' : '');
</script>

<div class="form">
  <TextField label="Title" bind:value={details.title} maxlength="200" placeholder={titleHint} />
  <TextField label="Description" bind:value={details.description} multiline maxlength="10000"
    placeholder="Where were you? Who said what? Future you will be glad you wrote it down." />
  <TextField label="Filmed on" bind:value={details.date} pattern={datePattern} autocomplete="off" error={dateError}
    hint={[dateHint, 'A day, or when unsure a month (1987-12), a year (1980) or years (1975-1982).'].filter(Boolean).join(' ')}
    onchange={ondatechange} onblur={() => (dateLeft = true)} />
  <TagInput label="People" bind:values={details.people} suggestions={names} placeholder="Add a name, press Enter" />
  <TagInput label="Filmed by" bind:values={details.authors} suggestions={names} placeholder="Who shot or edited it?" />
  <TagInput label="Tags" bind:values={details.tags} suggestions={tags} prefix="#" placeholder="holiday, birthday…" />
  <Checkbox label="Let family download this video" bind:checked={details.downloadable}
    hint="Adds Download and Save for offline. Admins can always download; guest links have their own setting." />
</div>

<style>
  .form { display: flex; flex-direction: column; gap: var(--sp-4); }
</style>
