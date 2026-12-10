<!--
  How background work runs: heavy jobs at once, quiet hours for tasks, and
  how often to look for new files. onsave(settings) throws an error meant
  for people when the server turns them down.
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import TextField from '../ui/TextField.svelte';

  let { settings, onsave } = $props();

  let heavyJobs = $state(untrack(() => settings.heavyJobs));
  let quiet = $state(untrack(() => !!settings.quietHours));
  let from = $state(untrack(() => settings.quietHours?.from ?? '01:00'));
  let to = $state(untrack(() => settings.quietHours?.to ?? '07:00'));
  let checkMinutes = $state(untrack(() => settings.checkMinutes));
  let saving = $state(false);
  let error = $state('');

  const edited = $derived({ heavyJobs, quietHours: quiet ? { from, to } : null, checkMinutes });
  const changed = $derived(JSON.stringify(edited) !== JSON.stringify(settings));

  const heavyChoices = Array.from({ length: 8 }, (_, i) => ({ value: i + 1, label: i ? `${i + 1} at once` : '1 at a time' }));
  const howOften = (minutes) => {
    if (!minutes) return 'Never';
    if (minutes === 24 * 60) return 'Once a day';
    if (minutes % 60 === 0) return minutes === 60 ? 'Every hour' : `Every ${minutes / 60} hours`;
    return `Every ${minutes} minutes`;
  };
  const checkChoices = $derived([...new Set([0, 5, 10, 15, 30, 60, 180, 360, 720, 1440, settings.checkMinutes])]
    .sort((a, b) => a - b).map((m) => ({ value: m, label: howOften(m) })));

  async function save() {
    saving = true;
    error = '';
    try {
      await onsave(edited);
    } catch (e) {
      error = e.message;
    }
    saving = false;
  }
</script>

<div class="form">
  <SelectField label="Heavy jobs" bind:value={heavyJobs} options={heavyChoices} />
  <SelectField label="Look for new files" bind:value={checkMinutes} options={checkChoices} />
  <div class="quiet">
    <Checkbox label="Quiet hours" hint="Tasks started here only run between these times, say overnight. New videos are still handled right away."
      bind:checked={quiet} />
    {#if quiet}
      <div class="times">
        <TextField label="From" type="time" bind:value={from} required />
        <TextField label="To" type="time" bind:value={to} required />
      </div>
    {/if}
  </div>
</div>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<div><Button variant="filled" disabled={!changed || saving} onclick={save}>{saving ? 'Saving…' : 'Save settings'}</Button></div>

<style>
  .form { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 240px), 1fr)); gap: var(--sp-4); align-items: start; }
  .quiet { grid-column: 1 / -1; display: flex; flex-direction: column; gap: var(--sp-3); }
  .times { display: flex; flex-wrap: wrap; gap: var(--sp-3); }
  .times > :global(*) { width: 160px; }
  .error { color: var(--brand); }
</style>
