<!-- A source's settings: review or not, minimum length, which folders. -->
<script>
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import TagInput from '../ui/TagInput.svelte';

  let { source, onclose, onsave } = $props();
  // Copies of the settings, edited here (selects bind to strings).
  let auto = $state(String(!!source.auto));
  let minSeconds = $state(String(source.minSeconds ?? 0));
  let folders = $state([...(source.folders ?? [])]);
  let saving = $state(false);

  async function save() {
    saving = true;
    try {
      await onsave({ auto: auto === 'true', minSeconds: +minSeconds, folders });
      onclose();
    } finally {
      saving = false;
    }
  }
</script>

<Dialog open title="{source.name}: settings" {onclose}>
  <SelectField label="New videos" bind:value={auto} options={[
    { value: 'false', label: 'Wait in the Inbox for me to publish' },
    { value: 'true', label: 'Appear in the library right away' },
  ]} />
  <SelectField label="Skip videos shorter than" bind:value={minSeconds} options={[
    { value: '0', label: 'Keep every length' },
    { value: '10', label: '10 seconds' },
    { value: '30', label: '30 seconds' },
    { value: '60', label: '1 minute' },
    { value: '180', label: '3 minutes' },
  ]} />
  <TagInput label="Only these folders" bind:values={folders} placeholder="e.g. Exports or 2024/Holidays"
    hint="Paths inside {source.name}. Leave empty to use all of it." />
  {#snippet actions()}
    <Button variant="ghost" onclick={onclose}>Cancel</Button>
    <Button variant="filled" disabled={saving} onclick={save}>{saving ? 'Saving…' : 'Save'}</Button>
  {/snippet}
</Dialog>
