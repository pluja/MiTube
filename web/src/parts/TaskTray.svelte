<!--
  For admins: the task runs going on, on every page but Tasks, and a toast
  wherever they are when one finishes.
-->
<script>
  import { untrack } from 'svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import Icon from '../ui/Icon.svelte';
  import { live } from '../lib/live.svelte.js';
  import { route, tasksUrl } from '../lib/router.svelte.js';
  import { noticeRuns } from '../lib/runs.svelte.js';
  import { runsShare, runsText } from '../lib/tasks.js';

  $effect(() => { live.tasks; untrack(noticeRuns); });

  const runs = $derived(live.tasks?.runs ?? []);
  const share = $derived(runsShare(runs));
</script>

{#if runs.length && route.path !== tasksUrl()}
  <a class="tray" href={tasksUrl()}>
    <Icon name="schedule" size={20} />
    <div class="body">
      <span>{runsText(runs)}</span>
      {#if share !== null}<ProgressBar value={share} label="Tasks" />{/if}
    </div>
  </a>
{/if}

<style>
  .tray {
    display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3) var(--sp-4);
    border-radius: var(--r-md); background: var(--bg); box-shadow: var(--shadow), 0 0 0 1px var(--border);
  }
  .tray:hover { background: var(--surface); }
  .body { flex: 1; display: flex; flex-direction: column; gap: 6px; font-size: var(--fs-sm); font-weight: var(--fw-medium); }
</style>
