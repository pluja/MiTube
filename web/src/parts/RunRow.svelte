<!--
  A task run that hasn't finished: how far along it is, and its controls.
  oncontrol(run, action): action is pause | resume | cancel | retry.
-->
<script>
  import ListRow from '../ui/ListRow.svelte';
  import Badge from '../ui/Badge.svelte';
  import Button from '../ui/Button.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import RunFailures from './RunFailures.svelte';
  import RunNotes from './RunNotes.svelte';
  import { relTime } from '../lib/format.js';
  import { runProgress, runShare, stateText } from '../lib/tasks.js';

  let { run, oncontrol } = $props();
  // Looking for new files has no videos to count, and can't be stopped.
  const aboutVideos = $derived(run.total > 0);
  const paused = $derived(run.state === 'paused');
  const started = $derived(`Started by ${run.by.name} ${relTime(run.started)}`);
</script>

<ListRow icon={paused ? 'pause' : 'schedule'}>
  {#snippet title()}{run.title}{/snippet}
  {#snippet meta()}
    <div class="meta">
      <span>{aboutVideos ? `${started} · ${runProgress(run)}` : started}</span>
      <ProgressBar value={aboutVideos ? runShare(run) : undefined} label={run.title} />
      <RunFailures {run} />
      <RunNotes {run} />
    </div>
  {/snippet}
  <Badge tone={paused ? 'warn' : 'neutral'}>{stateText(run)}</Badge>
  {#if aboutVideos}
    {#if run.failedCount}<Button variant="ghost" icon="refresh" label="Try the failed ones again" onclick={() => oncontrol(run, 'retry')} />{/if}
    {#if paused}
      <Button variant="ghost" icon="play" label="Resume" onclick={() => oncontrol(run, 'resume')} />
    {:else}
      <Button variant="ghost" icon="pause" label="Pause" onclick={() => oncontrol(run, 'pause')} />
    {/if}
    <Button variant="ghost" icon="close" label="Cancel" onclick={() => oncontrol(run, 'cancel')} />
  {/if}
</ListRow>

<style>
  .meta { display: flex; flex-direction: column; gap: var(--sp-2); max-width: 560px; }
</style>
