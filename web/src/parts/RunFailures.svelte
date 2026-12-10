<!--
  The videos a task run failed on, with what went wrong. The server lists
  the first 50. A check for damage offers to accept a file that changed.
-->
<script>
  import RunVideos from './RunVideos.svelte';
  import AcceptFile from './AcceptFile.svelte';

  let { run } = $props();
  const isCheck = $derived(run.kind === 'library.check');
  const summary = $derived(`Which ${run.failedCount === 1 ? 'video' : `${run.failedCount} videos`} failed`);
  const videos = $derived(run.failed.map((f) => ({ id: f.id, title: f.title, text: f.error })));
</script>

<RunVideos {summary} {videos} count={run.failedCount}>
  {#if isCheck}
    <p class="hint">Accept a new file only if you replaced it on purpose: its old fingerprint is forgotten, and a new one taken.</p>
  {/if}
  {#snippet after(video)}
    {#if isCheck && video.title}<AcceptFile {video} />{/if}
  {/snippet}
</RunVideos>

<style>
  .hint { margin-top: var(--sp-2); }
</style>
