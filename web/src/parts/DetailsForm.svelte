<script>
  import TextField from '../ui/TextField.svelte';
  import TagInput from '../ui/TagInput.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import { store } from '../lib/store.svelte.js';

  let { details = $bindable(), dateHint = '', titleHint = 'What happened?', ondatechange } = $props();
  const names = $derived(store.people.map((p) => p.name));
  const tags = $derived(store.facets.tags.map((t) => t.value));
</script>

<div class="form">
  <TextField label="Title" bind:value={details.title} maxlength="200" placeholder={titleHint} />
  <TextField label="Description" bind:value={details.description} multiline maxlength="10000"
    placeholder="Where were you? Who said what? Future you will be glad you wrote it down." />
  <TextField label="Filmed on" type="date" bind:value={details.date} hint={dateHint} onchange={ondatechange} />
  <TagInput label="People" bind:values={details.people} suggestions={names} placeholder="Add a name, press Enter" />
  <TagInput label="Filmed by" bind:values={details.authors} suggestions={names} placeholder="Who shot or edited it?" />
  <TagInput label="Tags" bind:values={details.tags} suggestions={tags} prefix="#" placeholder="holiday, birthday…" />
  <Checkbox label="Let family download this video" bind:checked={details.downloadable}
    hint="Adds Download and Save for offline. Admins can always download; guest links have their own setting." />
</div>

<style>
  .form { display: flex; flex-direction: column; gap: var(--sp-4); }
</style>
