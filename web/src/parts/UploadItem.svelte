<script>
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import DetailsForm from './DetailsForm.svelte';
  import { publish, retry, discard } from '../lib/uploads.svelte.js';
  import { bytes } from '../lib/format.js';
  import { watchUrl, editUrl } from '../lib/router.svelte.js';

  let { u } = $props();
  let noPreview = $state(false); // e.g. HEVC in Chrome/Firefox: uploads fine, just can't preview
  const pct = $derived(u.size ? u.sent / u.size : 0);
  const eta = $derived(u.rate > 0 ? Math.max(1, Math.round((u.size - u.sent) / u.rate)) : 0);
  const etaText = $derived(eta > 90 ? `${Math.round(eta / 60)} min left` : eta ? `${eta} s left` : '');
  const status = $derived({
    queued: 'Waiting…',
    uploading: `Uploading ${Math.floor(pct * 100)}% · ${bytes(u.sent)} of ${bytes(u.size)}${u.rate ? ` · ${bytes(u.rate)}/s · ${etaText}` : ''}`,
    uploaded: u.publish ? 'Publishing…' : 'Uploaded. Add details, then publish.',
    publishing: 'Publishing…',
    done: 'Published',
    failed: 'Upload failed',
  }[u.state]);
</script>

<article class="item" class:done={u.state === 'done'}>
  <div class="media">
    <!-- svelte-ignore a11y_media_has_caption -->
    <div class="frame">
      <video src="{u.preview}#t=1" muted preload="metadata"
        onloadeddata={(e) => (noPreview = !e.target.videoWidth)} onerror={() => (noPreview = true)}></video>
      {#if noPreview}<span class="no-preview"><Icon name="movie" size={32} />No preview in this browser.<br />It will still upload and play.</span>{/if}
    </div>
    <div class="name" title={u.name}><Icon name="movie" size={18} /><span>{u.name}</span></div>
  </div>

  <div class="main">
    {#if u.state === 'done'}
      <div class="published">
        <Icon name="check" />
        <div>
          <b>{u.video.title}</b>
          <p>Published to <code>{u.video.path}</code></p>
        </div>
        <Button href={watchUrl(u.video.id)} variant="tonal">Watch</Button>
        <Button href={editUrl(u.video.id)} variant="ghost" icon="edit" label="Edit" />
      </div>
    {:else}
      <DetailsForm bind:details={u.details} titleHint="Leave empty for one made from the date and place" ondatechange={() => (u.dateAuto = false)}
        dateHint={u.dateAuto ? "If the camera recorded when it was filmed, that date is used." : ''} />
    {/if}

    <footer>
      <div class="progress">
        <ProgressBar value={u.state === 'publishing' || (u.state === 'uploaded' && u.publish) ? null : u.state === 'done' ? 1 : pct}
          tone={u.state === 'done' ? 'good' : u.state === 'failed' ? 'bad' : 'brand'} />
        <p class="status" class:error={u.state === 'failed'}>{status}{#if u.error}<span class="err"> · {u.error}</span>{/if}</p>
      </div>
      <div class="actions">
        {#if u.state === 'failed'}
          <Button icon="refresh" onclick={() => retry(u)}>Retry</Button>
        {/if}
        {#if u.state !== 'done'}
          <Button variant="ghost" disabled={u.state === 'publishing'} onclick={() => discard(u)}>{u.state === 'uploaded' || u.state === 'failed' ? 'Discard' : 'Cancel'}</Button>
          <Button variant="brand" onclick={() => publish(u)} disabled={u.publish || u.state === 'failed'}>
            {u.publish ? (u.state === 'uploaded' || u.state === 'publishing' ? 'Publishing…' : 'Will publish when uploaded') : 'Publish'}
          </Button>
        {/if}
      </div>
    </footer>
  </div>
</article>

<style>
  .item {
    display: grid; grid-template-columns: 280px 1fr; gap: var(--sp-5);
    padding: var(--sp-5); border: 1px solid var(--border); border-radius: var(--r-md);
  }
  .media { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .frame { position: relative; }
  video { width: 100%; aspect-ratio: 16 / 9; object-fit: cover; border-radius: var(--r-sm); background: #000; display: block; }
  .no-preview {
    position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 6px;
    color: #bbb; font-size: var(--fs-xs); text-align: center; padding: var(--sp-3);
  }
  .name { display: flex; align-items: center; gap: 6px; color: var(--text-2); font-size: var(--fs-xs); min-width: 0; }
  .name span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .main { display: flex; flex-direction: column; gap: var(--sp-4); min-width: 0; }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3) var(--sp-4); }
  .progress { flex: 1; min-width: 220px; display: flex; flex-direction: column; gap: 6px; }
  .status { font-size: var(--fs-xs); color: var(--text-2); }
  .status.error, .err { color: var(--brand); }
  .actions { display: flex; gap: var(--sp-2); margin-left: auto; }
  .published { display: flex; align-items: center; gap: var(--sp-3); }
  .published > :global(svg) { color: var(--good); }
  .published div { flex: 1; min-width: 0; }
  .published p { color: var(--text-2); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .done { background: var(--surface); border-color: transparent; }
  @media (max-width: 760px) {
    .item { grid-template-columns: 1fr; padding: var(--sp-4); }
    .media video { max-height: 200px; }
  }
</style>
