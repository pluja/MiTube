<!--
  Accepts a video's original as it is now, for a file replaced on purpose:
  its fingerprint is forgotten and a new one taken. Then shows how that goes.
  video: { id, title }
-->
<script>
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { watchVideo } from '../lib/live.svelte.js';
  import { fingerprintState } from '../lib/tasks.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';

  let { video } = $props();

  let reading = $state(null); // { checksum, status }, once accepted
  let accepting = $state(false);
  let error = $state('');
  const shown = $derived(reading && fingerprintState(reading));
  const listening = $derived(!!shown && !shown.finished);

  async function accept() {
    const question = { title: `Accept the file of "${video.title}" as it is now?`,
      message: 'Only do this if you replaced it on purpose. Its old fingerprint is forgotten, and a new one taken.',
      confirmLabel: 'Accept the file', danger: true };
    if (!(await confirmDialog(question))) return;
    accepting = true;
    error = '';
    try {
      reading = await api.acceptFile(video.id);
    } catch (e) {
      error = e.message;
    }
    accepting = false;
  }

  let asked = 0;
  async function refresh() {
    const mine = ++asked;
    try {
      const answer = await api.checksum(video.id);
      if (mine === asked) reading = answer;
    } catch (e) {
      if (mine === asked) error = e.message;
    }
  }

  // Each step of the reading is a change to the video. Look once on
  // starting to listen too: it may have finished in between.
  $effect(() => {
    if (!listening) return;
    const stop = watchVideo(video.id, refresh);
    refresh();
    return stop;
  });
</script>

{#if shown}
  <span class="state {shown.tone}" role="status">{shown.text}</span>
{:else}
  <Button size="sm" disabled={accepting} onclick={accept}>Accept the new file</Button>
{/if}
{#if error}<span class="error" role="alert">{error}</span>{/if}

<style>
  .state { font-weight: var(--fw-medium); }
  .good { color: var(--good); }
  .bad, .error { color: var(--brand); }
</style>
