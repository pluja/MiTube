<!--
  The videos a task run failed on, with what went wrong. The server lists
  the first 50.
-->
<script>
  import RunVideos from './RunVideos.svelte';

  let { run } = $props();
  const summary = $derived(`Which ${run.failedCount === 1 ? 'video' : `${run.failedCount} videos`} failed`);
  const videos = $derived(run.failed.map((f) => ({ id: f.id, title: f.title, text: f.error })));
</script>

<RunVideos {summary} {videos} count={run.failedCount} />
