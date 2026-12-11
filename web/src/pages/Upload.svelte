<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import UploadItem from '../parts/UploadItem.svelte';
  import { uploads, addFiles, publish, clearDone } from '../lib/uploads.svelte.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { plural } from '../lib/format.js';

  const EXTRA = ['mov', 'mkv', 'avi', 'mts', 'm2ts', '3gp', 'wmv', 'mpg']; // video/* misses these
  const ACCEPT = ['video/*', ...EXTRA.map((e) => '.' + e)].join(',');
  const isVideo = (f) => f.type.startsWith('video/') || EXTRA.includes(f.name.split('.').pop().toLowerCase());
  let input = $state();
  let dragging = $state(false);

  const pending = $derived(uploads.filter((u) => u.state !== 'done' && !u.publish && u.state !== 'failed'));
  const doneCount = $derived(uploads.filter((u) => u.state === 'done').length);

  function drop(e) {
    e.preventDefault();
    dragging = false;
    const dropped = [...e.dataTransfer.files];
    const videos = dropped.filter(isVideo);
    const skipped = dropped.length - videos.length;
    if (skipped) showToast(`Skipped ${plural(skipped, 'file')} that ${skipped === 1 ? "isn't a video" : "aren't videos"}`);
    if (videos.length) addFiles(videos);
  }

</script>

<svelte:window ondragover={(e) => { e.preventDefault(); dragging = true; }} ondragleave={(e) => !e.relatedTarget && (dragging = false)} ondrop={drop} />

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can upload" />
{:else}
  <Page title="Upload videos">
    {#snippet actions()}
      {#if doneCount}<Button variant="ghost" onclick={clearDone}>Clear {doneCount} published</Button>{/if}
      {#if pending.length > 1}<Button variant="brand" onclick={() => pending.forEach(publish)}>Publish all ({pending.length})</Button>{/if}
    {/snippet}

    <button class="drop" class:dragging class:compact={uploads.length} type="button" onclick={() => input.click()}>
      <span class="circle"><Icon name="upload" size={uploads.length ? 24 : 48} /></span>
      <span class="text">
        <b>Drag and drop video files{uploads.length ? ' to add more' : ''}</b>
        <span>or click to choose. Originals are kept exactly as they are.</span>
      </span>
    </button>
    <input bind:this={input} type="file" accept={ACCEPT} multiple hidden
      onchange={(e) => { addFiles([...e.target.files]); e.target.value = ''; }} />

    <div class="list">
      {#each uploads as u (u.key)}<UploadItem {u} />{/each}
    </div>

    {#if uploads.length}
      <p class="note">You can keep browsing while files upload. Just don't close this tab until they're done.</p>
    {/if}
  </Page>
{/if}

<style>
  .drop {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--sp-4);
    min-height: 320px; padding: var(--sp-6); border: 2px dashed var(--border-strong); border-radius: var(--r-md);
    background: none; cursor: pointer; text-align: center; transition: background var(--dur), border-color var(--dur);
  }
  .drop:hover, .dragging { background: var(--surface); border-color: var(--text-2); }
  .dragging { border-color: var(--brand); }
  .drop.compact { flex-direction: row; min-height: 0; padding: var(--sp-4); text-align: left; }
  .circle { display: grid; place-items: center; width: 136px; height: 136px; border-radius: 50%; background: var(--surface); color: var(--text-2); }
  .compact .circle { width: 48px; height: 48px; }
  .text { display: flex; flex-direction: column; gap: 4px; }
  .text b { font-size: var(--fs-md); }
  .text span { color: var(--text-2); }
  .list { display: flex; flex-direction: column; gap: var(--sp-4); }
  .note { color: var(--text-2); font-size: var(--fs-xs); text-align: center; }
</style>
