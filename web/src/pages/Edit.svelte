<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import Badge from '../ui/Badge.svelte';
  import DetailsForm from '../parts/DetailsForm.svelte';
  import { api, videoSrc, pollVideo, subtitlesLang } from '../lib/api.js';
  import { isAdmin, session } from '../lib/session.svelte.js';
  import { navigate, watchUrl, editUrl } from '../lib/router.svelte.js';
  import { libraryChanged } from '../lib/store.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { player, closePlayer } from '../lib/player.svelte.js';
  import { bytes, duration, languageName } from '../lib/format.js';
  import { every, working } from '../lib/jobs.js';

  let { id } = $props();

  let video = $state(null);
  let details = $state(null);
  let error = $state('');
  let saving = $state(false);
  let thumbBusy = $state(false);
  let el = $state();
  let picker = $state();

  // The fields DetailsForm edits, as a fresh copy.
  const editable = (v) => ({
    title: v.title, description: v.description ?? '', date: v.date,
    tags: [...(v.tags ?? [])], people: [...(v.people ?? [])], downloadable: !!v.downloadable,
  });

  function setVideo(v) {
    video = v;
    if (!details) details = editable(v);
  }

  // This page has its own player; don't leave the mini-player on top of it.
  $effect(() => { if (player.video?.id === id) closePlayer(); });

  $effect(() => {
    api.video(id).then((r) => setVideo(r.video)).catch((e) => (error = e.message));
  });

  // While a web copy is being made, check on it every few seconds.
  $effect(() => {
    if (video?.transcode) return pollVideo(id, (v) => (video = v));
  });


  const dirty = $derived(video && details && JSON.stringify(details) !== JSON.stringify(editable(video)));

  async function save() {
    saving = true;
    try {
      const v = await api.editVideo(id, details);
      video = v;
      details = null;
      setVideo(v);
      libraryChanged();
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

  // Subtitles: ask for them, then check every few seconds until they're done.
  let subs = $state(null); // { state, error } while queued, working or failed
  $effect(() => {
    if (!session.features.subtitles) return;
    api.subtitleStatus(id).then((r) => (subs = r.status));
  });
  $effect(() => every(working(subs), async () => {
    subs = (await api.subtitleStatus(id)).status;
    if (!subs) video = (await api.video(id)).video;
  }));
  // AI suggestion for the title, description and tags; the admin picks what to use.
  let ai = $state(null); // job status; result: { title, description, tags }
  $effect(() => every(working(ai), async () => (ai = (await api.suggestion(id)).status)));
  async function suggest() {
    try { ai = (await api.requestSuggestion(id)).status; } catch (e) { showToast(e.message); }
  }
  const useTags = (tags) => (details.tags = [...new Set([...details.tags, ...tags.map((t) => t.toLowerCase())])]);

  async function makeSubtitles() {
    try { subs = (await api.requestSubtitles(id)).status; } catch (e) { showToast(e.message); }
  }

  async function retryWeb() {
    await api.retryWebCopy(id);
    video = (await api.video(id)).video;
  }

  async function trash() {
    const question = video.source
      ? `Hide "${video.title}"?\n\nThe file stays in ${video.source}. You can put it back from the Inbox.`
      : `Move "${video.title}" to the trash?\n\nThe folder is moved to library/.trash/. Nothing is deleted, and you can move it back by hand.`;
    if (!confirm(question)) return;
    try {
      await api.trashVideo(id);
      libraryChanged();
      showToast(video.source ? 'Hidden' : 'Moved to trash');
      navigate('/', { replace: true });
    } catch (e) {
      showToast(e.message);
    }
  }

  async function importCopy() {
    try {
      const v = await api.importVideo(id);
      libraryChanged();
      showToast('Copied into the library');
      navigate(editUrl(v.id), { replace: true });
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
  <Page title="Edit video" docTitle="Edit: {video.title}" width="wide">
    {#snippet subtitle()}<a class="back" href={watchUrl(id)}>← Back to video</a>{/snippet}
    {#snippet actions()}
      <Button variant="ghost" href={watchUrl(id)}>Cancel</Button>
      <Button variant="filled" onclick={save} disabled={!dirty || saving}>{saving ? 'Saving…' : 'Save'}</Button>
    {/snippet}

    <div class="grid">
      <section class="form">
        {#if session.features.aiTitles}
          <div class="card card-body ai">
            {#if working(ai)}
              <p class="hint">Looking at the video{ai.state === 'queued' ? ' (waiting for the model)' : ''}…</p>
              <ProgressBar />
            {:else if ai?.state === 'done'}
              {@const s = ai.result}
              <h2>Suggested</h2>
              <p><b>{s.title}</b></p>
              {#if s.description}<p class="hint">{s.description}</p>{/if}
              {#if s.tags?.length}<p class="hint">{s.tags.map((t) => '#' + t).join(' ')}</p>{/if}
              <div class="row">
                <Button size="sm" variant="filled" onclick={() => { details.title = s.title; if (s.description) details.description = s.description; useTags(s.tags ?? []); }}>Use all</Button>
                <Button size="sm" onclick={() => (details.title = s.title)}>Use title</Button>
                {#if s.description}<Button size="sm" onclick={() => (details.description = s.description)}>Use description</Button>{/if}
                <Button size="sm" variant="ghost" icon="refresh" onclick={suggest}>Try again</Button>
              </div>
            {:else}
              {#if ai?.state === 'failed'}<p class="hint err">{ai.error}</p>{/if}
              <div class="row">
                <Button icon="edit" onclick={suggest}>Suggest a title with AI</Button>
                <span class="hint">A few frames and what MiTube knows go to <b>{session.features.aiTitlesHost}</b>.
                  {#if video.titleModel}The current title is by {video.titleModel}.{/if}</span>
              </div>
            {/if}
          </div>
        {/if}
        <DetailsForm bind:details dateHint={video.dateGuessed ? "Unknown: this is only the file's date. Do you know when it was filmed?" : ''} />
      </section>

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
            {#if video.source}
              <dt>Source</dt><dd>{video.source} (read-only)</dd>
            {:else}
              <dt>Folder</dt><dd><code>{video.path}/</code></dd>
            {/if}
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

        {#if session.features.subtitles}
          <div class="card card-body">
            <h2>Subtitles</h2>
            {#if working(subs)}
              <p class="hint">{subs.state === 'queued' ? 'Waiting for the transcription service…' : 'Listening… this takes a moment.'}</p>
              <ProgressBar />
            {:else}
              {#if subs?.state === 'failed'}<p class="hint err">{subs.error}</p>{/if}
              {#if video.subtitles}
                <p class="hint">{video.captions ? `${languageName(subtitlesLang(video))}, from what's said in the video.` : 'No speech was found.'}
                  Saved as <code>{video.subtitles}</code> next to the video.</p>
              {:else}
                <p class="hint">Writes down what's said, in its language. The sound is sent to <b>{session.features.subtitlesHost}</b>.</p>
              {/if}
              <Button icon="refresh" disabled={!video.audioCodec} onclick={makeSubtitles}>{video.subtitles ? 'Redo subtitles' : 'Make subtitles'}</Button>
            {/if}
          </div>
        {/if}
        {#if video.source}
          <div class="card card-body">
            <h2>Keep a copy</h2>
            <p class="hint">Copies the file into your library, with its details and comments, so it's archived with the
              rest even if {video.source} goes away.</p>
            <Button icon="library" onclick={importCopy}>Import into library</Button>
          </div>
        {/if}
        <div class="card card-body danger">
          <h2>Remove</h2>
          {#if video.source}
            <p class="hint">Hides it from MiTube. The file stays in {video.source}; put it back from the Inbox.</p>
            <Button icon="delete" onclick={trash}>Hide</Button>
          {:else}
            <p class="hint">Moves the folder to <code>library/.trash/</code>. MiTube never deletes your files.</p>
            <Button icon="delete" onclick={trash}>Move to trash</Button>
          {/if}
        </div>
      </aside>
    </div>
  </Page>
{/if}

<style>
  .ai { margin-bottom: var(--sp-5); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); }
  .back { color: var(--text-2); font-size: var(--fs-sm); }
  .back:hover { color: var(--text); }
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
