<script>
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import UploadItem from '../parts/UploadItem.svelte';
  import { uploads, addFiles, publish, clearDone } from '../lib/uploads.svelte.js';
  import { isAdmin } from '../lib/session.svelte.js';

  const ACCEPT = 'video/*,.mov,.mkv,.avi,.mts,.m2ts,.3gp,.wmv,.mpg';
  let input = $state();
  let dragging = $state(false);

  const pending = $derived(uploads.filter((u) => u.state !== 'done' && !u.publish && u.state !== 'failed'));
  const doneCount = $derived(uploads.filter((u) => u.state === 'done').length);

  function drop(e) {
    e.preventDefault();
    dragging = false;
    const files = [...e.dataTransfer.files].filter((f) => f.type.startsWith('video/') || /\.(mov|mkv|avi|mts|m2ts|3gp|wmv|mpg)$/i.test(f.name));
    if (files.length) addFiles(files);
  }

  $effect(() => { document.title = 'Upload - MiTube'; });
</script>

<svelte:window ondragover={(e) => { e.preventDefault(); dragging = true; }} ondragleave={(e) => !e.relatedTarget && (dragging = false)} ondrop={drop} />

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can upload" />
{:else}
  <div class="page">
    <header>
      <h1>Upload videos</h1>
      <div class="head-actions">
        {#if doneCount}<Button variant="ghost" onclick={clearDone}>Clear {doneCount} published</Button>{/if}
        {#if pending.length > 1}<Button variant="brand" onclick={() => pending.forEach(publish)}>Publish all ({pending.length})</Button>{/if}
      </div>
    </header>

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
  </div>
{/if}

<style>
  .page { max-width: 1100px; margin: 0 auto; padding: var(--sp-5) var(--gutter) var(--sp-6); display: flex; flex-direction: column; gap: var(--sp-5); }
  header { display: flex; justify-content: space-between; align-items: center; gap: var(--sp-3); flex-wrap: wrap; }
  h1 { font-size: 28px; }
  .head-actions { display: flex; gap: var(--sp-2); }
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
