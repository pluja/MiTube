<!--
  Starts a task: which videos, whether only those still missing it, the
  kind's options, and what that comes to before anything starts.
  onstarted(run) once it has started; it closes itself then, and onclose
  follows once it's closed.
-->
<script>
  import { untrack } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import { api } from '../lib/api.js';
  import { store } from '../lib/store.svelte.js';
  import { estimateText, onlyMissingChoice, skippedText, taskRequest } from '../lib/tasks.js';

  let { kind, onclose, onstarted } = $props();

  const scopeNames = { all: 'All videos', year: 'A year', person: 'A person', source: 'A source' };
  const pickerNames = { year: 'Year', person: 'Person', source: 'Source' };
  const pickers = $derived({ year: store.facets.years ?? [], person: store.facets.people ?? [], source: store.facets.sources ?? [] });
  // A scope with nothing to pick, like sources when there are none, isn't offered.
  const scopes = $derived(kind.scopes.filter((s) => s === 'all' || pickers[s].length));

  let scope = $state(untrack(() => kind.scopes[0]));
  let picked = $state(untrack(() => Object.fromEntries(Object.entries(pickers).map(([s, list]) => [s, list[0]?.value ?? '']))));
  let onlyMissing = $state(true);
  let options = $state(untrack(() => Object.fromEntries(kind.options.map((o) => [o.id, o.choices[0]?.value ?? '']))));
  const request = $derived(taskRequest(kind, { scope, value: picked[scope], onlyMissing, options }));

  // Closed with the dialog's close(), which hands focus back to what opened it.
  let open = $state(true);
  let estimate = $state(null); // { videos, seconds, audioSeconds, skipped }
  let error = $state('');
  let starting = $state(false);

  $effect(() => {
    const asked = request;
    let current = true;
    estimate = null;
    error = '';
    api.estimateTask(asked).then((e) => { if (current) estimate = e; }, (e) => { if (current) error = e.message; });
    return () => (current = false);
  });

  async function start() {
    starting = true;
    error = '';
    try {
      const run = await api.startTask(request);
      open = false;
      onstarted(run);
    } catch (e) {
      error = e.message;
    }
    starting = false;
  }
</script>

<Dialog bind:open title={kind.title} {onclose}>
  <p class="muted">{kind.description}</p>
  {#if scopes.length > 1}
    <SelectField label="Which videos" bind:value={scope} options={scopes.map((s) => ({ value: s, label: scopeNames[s] }))} />
  {/if}
  {#if scope !== 'all'}
    <SelectField label={pickerNames[scope]} bind:value={picked[scope]}
      options={pickers[scope].map((f) => ({ value: f.value, label: `${f.value} (${f.count})` }))} />
  {/if}
  {#if kind.onlyMissing === 'choice'}
    {@const choice = onlyMissingChoice(kind)}
    <Checkbox label={choice.label} hint={choice.hint} bind:checked={onlyMissing} />
  {/if}
  {#each kind.options as o (o.id)}
    <SelectField label={o.title} bind:value={options[o.id]} options={o.choices.map((c) => ({ value: c.value, label: c.title }))} />
  {/each}
  {#if kind.sendsTo}<p class="muted">Video data goes to <b>{kind.sendsTo}</b>.</p>{/if}
  <p class="estimate" aria-live="polite">{#if estimate}{estimateText(estimate)}{:else if !error}Counting…{/if}</p>
  {#if estimate?.skipped}<p class="muted">{skippedText(estimate, kind)}</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    <Button variant="filled" disabled={!estimate?.videos || starting} onclick={start}>{starting ? 'Starting…' : 'Start'}</Button>
  {/snippet}
</Dialog>

<style>
  .muted { color: var(--text-2); }
  .estimate { font-weight: var(--fw-medium); }
  .error { color: var(--brand); }
</style>
