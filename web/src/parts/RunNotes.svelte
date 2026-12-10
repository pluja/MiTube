<!--
  What a task run noted about videos it did, worth a look but not failures.
  The server lists the first 50.
-->
<script>
  import RunVideos from './RunVideos.svelte';
  import { plural } from '../lib/format.js';

  let { run } = $props();
  const videos = $derived(run.notes.map((n) => ({ id: n.id, title: n.title, text: n.note })));
</script>

<RunVideos summary="Notes on {plural(run.noteCount, 'video')}" {videos} count={run.noteCount} />
