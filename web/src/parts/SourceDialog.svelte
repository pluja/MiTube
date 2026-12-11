<script>
  import { untrack } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import TagInput from '../ui/TagInput.svelte';

  // onsave fails with what went wrong, said here. The source is what this dialog opened with.
  let { source, onclose, onsave } = $props();
  let auto = $state(untrack(() => !!source.auto));
  let minSeconds = $state(untrack(() => source.minSeconds ?? 0));
  let folders = $state(untrack(() => [...(source.folders ?? [])]));
  let saving = $state(false);
  let error = $state('');

  async function save() {
    saving = true;
    error = '';
    try {
      await onsave({ auto, minSeconds, folders });
      onclose();
    } catch (e) {
      error = e.message;
    }
    saving = false;
  }
</script>

<Dialog open title="{source.name}: settings" {onclose}>
  <SelectField label="New videos" bind:value={auto} options={[
    { value: false, label: 'Wait in the Inbox for me to publish' },
    { value: true, label: 'Appear in the library right away' },
  ]} />
  <SelectField label="Skip videos shorter than" bind:value={minSeconds} options={[
    { value: 0, label: 'Keep every length' },
    { value: 10, label: '10 seconds' },
    { value: 30, label: '30 seconds' },
    { value: 60, label: '1 minute' },
    { value: 180, label: '3 minutes' },
  ]} />
  <TagInput label="Only these folders" bind:values={folders} placeholder="e.g. Exports or 2024/Holidays"
    hint="Paths inside {source.name}. Leave empty to use all of it." />
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <Button variant="ghost" onclick={onclose}>Cancel</Button>
    <Button variant="filled" disabled={saving} onclick={save}>{saving ? 'Saving…' : 'Save'}</Button>
  {/snippet}
</Dialog>

<style>
  .error { color: var(--brand); font-size: var(--fs-sm); }
</style>
