<script>
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import Badge from '../ui/Badge.svelte';
  import DetailsForm from '../parts/DetailsForm.svelte';
  import { api, videoSrc } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { navigate, watchUrl } from '../lib/router.svelte.js';
  import { loadFacets, store } from '../lib/store.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { player, closePlayer } from '../lib/player.svelte.js';
  import { bytes, duration } from '../lib/format.js';

  let { id } = $props();

  let video = $state(null);
  let details = $state(null);
  let error = $state('');
  let saving = $state(false);
  let thumbBusy = $state(false);
  let el = $state();
  let picker = $state();

  function setVideo(v) {
    video = v;
    if (!details) details = { title: v.title, description: v.description ?? '', date: v.date, tags: [...(v.tags ?? [])], people: [...(v.people ?? [])] };
  }

  // This page has its own player; don't leave the mini-player on top of it.
  $effect(() => { if (player.video?.id === id) closePlayer(); });

  $effect(() => {
    api.video(id).then((r) => setVideo(r.video)).catch((e) => (error = e.message));
  });

  // While a web copy is being made, check on it every few seconds.
  $effect(() => {
    if (!video?.transcode) return;
    const t = setInterval(() => api.video(id).then((r) => (video = r.video)), 3000);
    return () => clearInterval(t);
  });

  $effect(() => { if (video) document.title = `Edit: ${video.title} - MiTube`; });

  const dirty = $derived(video && details && JSON.stringify(details) !== JSON.stringify({
    title: video.title, description: video.description ?? '', date: video.date, tags: video.tags ?? [], people: video.people ?? [] }));

  async function save() {
    saving = true;
    try {
      const v = await api.editVideo(id, details);
      video = v;
      details = null;
      setVideo(v);
      loadFacets();
      store.version++;
      showToast('Saved');
    } catch (e) {
      showToast(e.message);
    }
    saving = false;
  }

  async function useFrame() {
    thumbBusy = true;
    try { video = await api.thumbFromFrame(id, el.currentTime); showToast('Thumbnail updated'); }
    catch (e) { showToast(e.message); }
    thumbBusy = false;
  }

  async function useImage(file) {
    if (!file) return;
    thumbBusy = true;
    try { video = await api.thumbFromImage(id, file); showToast('Thumbnail updated'); }
    catch (e) { showToast(e.message); }
    thumbBusy = false;
  }

  async function retryWeb() {
    await api.retryWebCopy(id);
    video = (await api.video(id)).video;
  }

  async function trash() {
    if (!confirm(`Move "${video.title}" to the trash?\n\nThe folder is moved to library/.trash/. Nothing is deleted, and you can move it back by hand.`)) return;
    try {
      await api.trashVideo(id);
      loadFacets();
      store.version++;
      showToast('Moved to trash');
      navigate('/', { replace: true });
    } catch (e) {
      showToast(e.message);
    }
  }

  const webState = $derived(
    !video ? null
    : video.transcode?.state === 'failed' ? { tone: 'bad', text: 'Conversion failed' }
    : video.transcode ? { tone: 'warn', text: video.transcode.state === 'queued' ? 'Waiting to convert' : `Converting ${Math.floor((video.transcode.progress ?? 0) * 100)}%` }
    : video.web ? { tone: 'good', text: 'Web copy ready' }
    : { tone: 'neutral', text: 'Plays as-is' });
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can edit videos" />
{:else if error}
  <EmptyState icon="search" title="This video isn't available">{error}</EmptyState>
{:else if video && details}
  <div class="page">
    <header>
      <div>
        <h1>Edit video</h1>
        <a class="back" href={watchUrl(id)}>← Back to video</a>
      </div>
      <div class="head-actions">
        <Button variant="ghost" href={watchUrl(id)}>Cancel</Button>
        <Button variant="filled" onclick={save} disabled={!dirty || saving}>{saving ? 'Saving…' : 'Save'}</Button>
      </div>
    </header>

    <div class="grid">
      <section class="form"><DetailsForm bind:details /></section>

      <aside>
        <div class="card">
          <!-- svelte-ignore a11y_media_has_caption -->
          <video bind:this={el} src={videoSrc(id, video.web)} controls preload="metadata" playsinline></video>
          <div class="card-body">
            <h2>Thumbnail</h2>
            <div class="thumb-row">
              {#if video.thumb}<img src={video.thumb} alt="Current thumbnail" />{/if}
              <div class="thumb-actions">
                <Button icon="image" onclick={useFrame} disabled={thumbBusy}>Use current frame</Button>
                <Button variant="ghost" icon="upload" onclick={() => picker.click()} disabled={thumbBusy}>Upload a picture</Button>
                <input bind:this={picker} type="file" accept="image/*" hidden onchange={(e) => { useImage(e.target.files[0]); e.target.value = ''; }} />
              </div>
            </div>
            <p class="hint">Pause the video on a nice moment, then use that frame.</p>
          </div>
        </div>

        <div class="card card-body">
          <h2>File</h2>
          <dl>
            <dt>Folder</dt><dd><code>{video.path}/</code></dd>
            <dt>Original</dt><dd><code>{video.video}</code> · {bytes(video.size)}</dd>
            <dt>Format</dt><dd>{video.videoCodec ?? '?'}{video.audioCodec ? ` / ${video.audioCodec}` : ''}{video.width ? ` · ${video.width}×${video.height}` : ''} · {duration(video.duration)}</dd>
            <dt>Playback</dt><dd><Badge tone={webState.tone}>{webState.text}</Badge></dd>
          </dl>
          {#if video.transcode?.state === 'working'}<ProgressBar value={video.transcode.progress ?? 0} />{/if}
          {#if video.transcode?.state === 'failed'}
            <p class="hint err">{video.transcode.error}</p>
            <Button size="sm" icon="refresh" onclick={retryWeb}>Try again</Button>
          {/if}
          {#if video.web}<p class="hint">Browsers get <code>{video.web}</code>, a copy made so it plays everywhere. Downloads always give the original.</p>{/if}
        </div>

        <div class="card card-body danger">
          <h2>Remove</h2>
          <p class="hint">Moves the folder to <code>library/.trash/</code>. MiTube never deletes your files.</p>
          <Button icon="delete" onclick={trash}>Move to trash</Button>
        </div>
      </aside>
    </div>
  </div>
{/if}

<style>
  .page { max-width: 1200px; margin: 0 auto; padding: var(--sp-5) var(--gutter) var(--sp-6); }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-3); margin-bottom: var(--sp-5); flex-wrap: wrap; }
  h1 { font-size: 28px; }
  .back { color: var(--text-2); font-size: var(--fs-sm); }
  .back:hover { color: var(--text); }
  .head-actions { display: flex; gap: var(--sp-2); }
  .grid { display: grid; grid-template-columns: minmax(0, 1fr) 400px; gap: var(--sp-6); align-items: start; }
  @media (max-width: 960px) { .grid { grid-template-columns: 1fr; } }
  aside { display: flex; flex-direction: column; gap: var(--sp-4); }
  .card { border-radius: var(--r-md); background: var(--surface); overflow: hidden; }
  .card-body { padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-3); }
  video { width: 100%; aspect-ratio: 16 / 9; background: #000; display: block; }
  h2 { font-size: var(--fs-md); }
  .thumb-row { display: flex; gap: var(--sp-3); align-items: center; }
  .thumb-row img { width: 140px; aspect-ratio: 16 / 9; object-fit: cover; border-radius: var(--r-sm); }
  .thumb-actions { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); }
  .hint { color: var(--text-2); font-size: var(--fs-xs); }
  .err { color: var(--brand); }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px var(--sp-3); margin: 0; font-size: var(--fs-sm); }
  dt { color: var(--text-2); }
  dd { margin: 0; overflow-wrap: anywhere; }
  code { font-size: var(--fs-xs); }
</style>
