<!--
  A video's changes, newest first, each with Restore while its field is still as the change left it.
  version: bump it when the video changed some other way, to read the list again.
  onrestore(video, field): after a restore, with the video as it is now.
-->
<script>
  import { untrack } from 'svelte';
  import ListRow from '../ui/ListRow.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { relTime } from '../lib/format.js';
  import { changeText, changedBy } from '../lib/history.js';
  import { showToast, showError } from '../lib/toast.svelte.js';

  let { id, version = 0, onrestore } = $props();

  let changes = $state(null);
  let error = $state('');
  let restoring = $state(false);
  let showAll = $state(false);
  const few = 5;
  const listed = $derived(showAll ? changes : changes?.slice(0, few));

  let asked = 0;
  async function load() {
    const mine = ++asked;
    try {
      const r = await api.history(id);
      if (mine === asked) [changes, error] = [r.changes, ''];
    } catch (e) {
      if (mine === asked) error = e.message;
    }
  }
  $effect(() => { version; untrack(load); });

  async function restore(change) {
    restoring = true;
    try {
      onrestore?.(await api.restoreChange(id, change.id), change.field);
      showToast('Restored');
    } catch (e) {
      showError(e.message);
    }
    restoring = false;
    load();
  }
</script>

{#if error}
  <p class="hint err">{error}</p>
{:else if changes && !changes.length}
  <p class="hint">No changes yet. Each save is listed here, with who made it.</p>
{:else if changes}
  <ul class="rows">
    {#each listed as change (change.id)}
      <ListRow>
        {#snippet title()}{changeText(change)}{/snippet}
        {#snippet meta()}{changedBy(change.by)} · {relTime(change.at)}{/snippet}
        {#if change.restorable}
          <Button size="sm" disabled={restoring} onclick={() => restore(change)}>Restore</Button>
        {/if}
      </ListRow>
    {/each}
  </ul>
  {#if changes.length > few}
    <Button size="sm" variant="ghost" onclick={() => (showAll = !showAll)}>{showAll ? 'Show fewer' : `Show all ${changes.length}`}</Button>
  {/if}
{/if}

<style>
  .hint { color: var(--text-2); font-size: var(--fs-xs); }
  .err { color: var(--brand); }
</style>
