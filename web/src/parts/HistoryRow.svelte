<!--
  A finished task run: how it went, who started it, when it ended, and the
  videos it failed on. onretry(run) puts those back in line.
-->
<script>
  import ListRow from '../ui/ListRow.svelte';
  import Button from '../ui/Button.svelte';
  import RunFailures from './RunFailures.svelte';
  import { relTime } from '../lib/format.js';
  import { outcome } from '../lib/tasks.js';

  let { run, onretry } = $props();
  const how = $derived(outcome(run));
  const icons = { good: 'check', warn: 'warning', bad: 'warning', neutral: 'close' };
  // A cancelled run is started again instead.
  const retryable = $derived(run.failedCount > 0 && run.state !== 'cancelled');
</script>

<ListRow icon={icons[how.tone]}>
  {#snippet title()}{run.title}{/snippet}
  {#snippet meta()}
    <span>{how.text} · {run.by.name} · {relTime(run.finished)}</span>
    <RunFailures {run} />
  {/snippet}
  {#if retryable}<Button size="sm" icon="refresh" onclick={() => onretry(run)}>Retry failed</Button>{/if}
</ListRow>
