<!--
  A finished task run: how it went, who started it, when it ended, the
  videos it failed on and what it noted. onretry(run) puts the failed ones
  back in line. kind: the run's, from the catalog; what a run of AI titles
  changed can be put back.
-->
<script>
  import ListRow from '../ui/ListRow.svelte';
  import Button from '../ui/Button.svelte';
  import RunFailures from './RunFailures.svelte';
  import RunNotes from './RunNotes.svelte';
  import RunVideos from './RunVideos.svelte';
  import { api } from '../lib/api.js';
  import { libraryChanged } from '../lib/store.svelte.js';
  import { plural, relTime } from '../lib/format.js';
  import { outcome, skippedByVideo, undoable, undoText } from '../lib/tasks.js';
  import { showToast } from '../lib/toast.svelte.js';

  let { run, kind, onretry } = $props();
  const how = $derived(outcome(run));
  const icons = { good: 'check', warn: 'warning', bad: 'warning', neutral: 'close' };
  // A cancelled run is started again instead.
  const retryable = $derived(run.failedCount > 0 && run.state !== 'cancelled');

  let undoing = $state(false);
  let undone = $state(null); // the undo's answer: { restored, skipped }

  async function undo() {
    const question = `Undo "${run.title}"?\n\nWhat it changed in ${plural(run.done, 'video')} goes back to how it was before. Anything changed since is left as it is.`;
    if (!confirm(question)) return;
    undoing = true;
    try {
      undone = await api.undoRun(run.id);
      libraryChanged();
    } catch (e) {
      showToast(e.message);
    }
    undoing = false;
  }
</script>

<ListRow icon={icons[how.tone]}>
  {#snippet title()}{run.title}{/snippet}
  {#snippet meta()}
    <span>{how.text} · {run.by.name} · {relTime(run.finished)}</span>
    <RunFailures {run} />
    <RunNotes {run} />
    {#if undone}
      <p class="undone" role="status">{undoText(undone)}</p>
      <RunVideos summary="Which were left, and why" videos={skippedByVideo(undone.skipped)} />
    {/if}
  {/snippet}
  {#if retryable}<Button size="sm" icon="refresh" onclick={() => onretry(run)}>Retry failed</Button>{/if}
  {#if undoable(run, kind) && !undone}
    <Button size="sm" icon="back" label="Undo this AI run" disabled={undoing} onclick={undo}>Undo</Button>
  {/if}
</ListRow>

<style>
  .undone { margin-top: var(--sp-1); color: var(--text); font-weight: var(--fw-medium); }
</style>
