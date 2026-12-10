<!--
  One of the queues background work waits in: what it's on, what waits,
  what failed, and its controls.
  oncontrol(queue, action): action is pause | resume | cancel (what waits) | retry (what failed).
-->
<script>
  import ListRow from '../ui/ListRow.svelte';
  import Badge from '../ui/Badge.svelte';
  import Button from '../ui/Button.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import { queueText } from '../lib/tasks.js';

  let { queue, oncontrol } = $props();
</script>

<ListRow icon={queue.paused ? 'pause' : 'list'}>
  {#snippet title()}{queue.title}{/snippet}
  {#snippet meta()}
    <div class="meta">
      <span>{queueText(queue)}</span>
      {#if queue.why}<span class="why">{queue.why}</span>{/if}
      {#if queue.working?.progress}<ProgressBar value={queue.working.progress} label="{queue.title}: {queue.working.title}" />{/if}
    </div>
  {/snippet}
  {#if queue.paused}<Badge tone="warn">Paused</Badge>{/if}
  {#if queue.failed}<Button variant="ghost" icon="refresh" label="Try the failed ones again" onclick={() => oncontrol(queue, 'retry')} />{/if}
  {#if queue.paused}
    <Button variant="ghost" icon="play" label="Resume" onclick={() => oncontrol(queue, 'resume')} />
  {:else}
    <Button variant="ghost" icon="pause" label="Pause" onclick={() => oncontrol(queue, 'pause')} />
  {/if}
  {#if queue.waiting}<Button variant="ghost" icon="close" label="Cancel what's waiting" onclick={() => oncontrol(queue, 'cancel')} />{/if}
</ListRow>

<style>
  .meta { display: flex; flex-direction: column; gap: var(--sp-2); max-width: 560px; }
  .why { color: var(--text); }
</style>
