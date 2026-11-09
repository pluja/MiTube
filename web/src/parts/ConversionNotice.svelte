<!-- Shown while a browser-friendly copy of the video is being made. -->
<script>
  import ProgressBar from '../ui/ProgressBar.svelte';
  let { status } = $props(); // video.transcode
  const pct = $derived(Math.floor((status.progress ?? 0) * 100));
</script>

<div class="notice">
  <p>
    {#if status.state === 'failed'}This video couldn't be converted for this browser. An admin can try again from Edit.
    {:else}Preparing a version that plays on every device{status.state === 'working' ? ` (${pct}%)` : ''}. If it doesn't play here yet, it will in a few minutes.{/if}
  </p>
  {#if status.state === 'working'}<ProgressBar value={status.progress ?? 0} />{/if}
</div>

<style>
  .notice { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-3); padding: var(--sp-3); border-radius: var(--r-sm); background: var(--surface); color: var(--text-2); font-size: var(--fs-sm); }
</style>
