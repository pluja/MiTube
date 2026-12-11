<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import Badge from '../ui/Badge.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import DetailsForm from '../parts/DetailsForm.svelte';
  import FaceReview from '../parts/FaceReview.svelte';
  import VideoHistory from '../parts/VideoHistory.svelte';
  import { untrack } from 'svelte';
  import { api, videoSrc, subtitlesLang } from '../lib/api.js';
  import { oneAtATime } from '../lib/fetching.js';
  import { isAdmin, session } from '../lib/session.svelte.js';
  import { askBeforeLeaving, navigate, watchUrl, editUrl, faceKey, faceUrl } from '../lib/router.svelte.js';
  import { libraryChanged, store } from '../lib/store.svelte.js';
  import { showToast, showUndo, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { player, closePlayer } from '../lib/player.svelte.js';
  import { bytes, duration, languageName } from '../lib/format.js';
  import { working } from '../lib/jobs.js';
  import { watchVideo } from '../lib/live.svelte.js';
  import { keptText, mergeDetails } from '../lib/details.js';

  let { id } = $props();

  let video = $state(null);
  let details = $state(null);
  let error = $state('');
  let saving = $state(false);
  let thumbBusy = $state(false);
  let el = $state();
  let picker = $state();

  // Copies the arrays, so editing never mutates `video`.
  const editable = (v) => ({
    title: v.title, description: v.description ?? '', date: v.date,
    tags: [...(v.tags ?? [])], people: [...(v.people ?? [])], authors: [...(v.authors ?? [])], downloadable: !!v.downloadable,
  });


  // This page has its own player; don't leave the mini-player on top of it.
  $effect(() => { if (player.video?.id === id) closePlayer(); });

  $effect(() => {
    api.video(id).then((r) => { video = r.video; details ??= editable(r.video); }).catch((e) => (error = e.message));
  });

  // Work on it in the background (a web copy, subtitles, faces) changes it as it goes.
  $effect(() => watchVideo(id, () => Promise.all([syncVideo(), session.features.subtitles && loadSubs()])));

  let faces = $state(null); // { faces, scanned }
  let naming = $state(null); // a one-face group for FaceReview
  const shownFaces = $derived((faces?.faces ?? []).filter((f) => !f.ignored));
  // One at a time, so a slow answer never overwrites a newer one.
  const syncFaces = oneAtATime(async () => {
    faces = await api.videoFaces(id).catch(() => faces);
    await syncVideo();
  });
  $effect(() => { id; store.version; if (session.features.faces) untrack(syncFaces); });

  // Naming a face, an AI run or the Inbox change the video on the server:
  // carry that into the form without losing what's being typed there.
  let asked = 0;
  async function syncVideo() {
    if (!video || !details) return;
    const mine = ++asked;
    const v = await api.video(id).then((r) => r.video, () => null);
    if (!v || mine !== asked) return;
    const before = editable(video), after = editable(v);
    const merged = mergeDetails(details, before, after);
    details = merged.details;
    if (merged.kept.length) showToast(keptText(merged.kept));
    if (JSON.stringify(before) !== JSON.stringify(after)) historyVersion++;
    video = v;
  }
  const nameFace = (f) => (naming = { key: faceKey(f), person: f.person || f.like || '', guess: '', videos: 1, faces: [f] });

  const dirty = $derived(video && details && JSON.stringify(details) !== JSON.stringify(editable(video)));

  // Unsaved changes: leaving asks first, closing the tab too, and Ctrl/Cmd+S saves.
  let leaveAnyway = false; // the video went: there's nothing left here to save
  const confirmDiscard = () => confirmDialog({ title: 'Discard your changes?', message: "What you changed in this video isn't saved yet.",
    confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true });
  $effect(() => askBeforeLeaving(() => leaveAnyway || !dirty || confirmDiscard()));
  $effect(() => {
    if (!dirty) return;
    const warn = (e) => e.preventDefault();
    addEventListener('beforeunload', warn);
    return () => removeEventListener('beforeunload', warn);
  });
  function saveByKey(e) {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 's') return;
    e.preventDefault();
    if (dirty && !saving) save();
  }

  function discard() {
    const typed = details;
    details = editable(video);
    showUndo('Changes discarded', () => (details = typed));
  }

  let historyVersion = $state(0);
  // What's being typed in the other fields stays.
  function restored(v, field) {
    asked++; // what syncVideo is fetching is older
    video = v;
    details[field] = editable(v)[field];
    libraryChanged();
  }

  async function save() {
    saving = true;
    try {
      video = await api.editVideo(id, details);
      asked++; // what syncVideo is fetching is older
      details = editable(video);
      historyVersion++;
      libraryChanged();
      showToast('Saved');
    } catch (e) {
      showError(e.message);
    }
    saving = false;
  }

  async function useFrame() {
    thumbBusy = true;
    try { video = await api.thumbFromFrame(id, el.currentTime); showToast('Thumbnail updated'); }
    catch (e) { showError(e.message); }
    thumbBusy = false;
  }

  async function useImage(file) {
    if (!file) return;
    thumbBusy = true;
    try { video = await api.thumbFromImage(id, file); showToast('Thumbnail updated'); }
    catch (e) { showError(e.message); }
    thumbBusy = false;
  }

  let subs = $state(null); // { state, error } while queued, working or failed
  const loadSubs = () => api.subtitleStatus(id).then((r) => (subs = r.status), (e) => showError(e.message));
  $effect(() => { if (session.features.subtitles) loadSubs(); });
  let ai = $state(null); // job status; result: { title, description, tags }
  const loadSuggestion = () => api.suggestion(id).then((r) => (ai = r.status), (e) => showError(e.message));
  $effect(() => { if (working(ai)) return watchVideo(id, loadSuggestion); });
  async function suggest() {
    try { ai = (await api.requestSuggestion(id)).status; } catch (e) { showError(e.message); }
  }
  function useTags(tags) {
    details.tags = [...new Set([...details.tags, ...tags.map((t) => t.toLowerCase())])];
  }

  let spoken = $state(''); // empty: the service tells
  const spokenOptions = $derived([
    { value: '', label: 'Detect it' },
    ...(session.features.subtitlesLanguages ?? []).map((code) => ({ value: code, label: languageName(code) })),
  ]);
  async function makeSubtitles() {
    const replace = video.subtitlesEdited ? video.subtitles : '';
    if (replace && !(await confirmDialog({ title: 'Redo subtitles fixed by hand?',
      message: 'Someone fixed lines of these subtitles by hand. New subtitles replace them, fixes and all.',
      confirmLabel: 'Redo them', cancelLabel: 'Keep them', danger: true }))) return;
    try { subs = (await api.requestSubtitles(id, spoken, { replace })).status; } catch (e) { showError(e.message); }
  }

  async function retryWeb() {
    try {
      await api.retryWebCopy(id);
      video = (await api.video(id)).video;
    } catch (e) {
      showError(e.message);
    }
  }

  // A source video's file stays where it is, so hiding it can be undone.
  async function hide() {
    if (dirty && !(await confirmDiscard())) return;
    const { title, decision = '' } = video;
    try {
      await api.trashVideo(id);
    } catch (e) {
      showError(e.message);
      return;
    }
    libraryChanged();
    showUndo(`Hid "${title}"`, async () => {
      await api.decide({ ids: [id], decision });
      libraryChanged();
      showToast(`Put back "${title}"`);
    });
    leaveAnyway = true;
    navigate('/', { replace: true });
  }

  async function trash() {
    const question = { title: `Move "${video.title}" to the trash?`, confirmLabel: 'Move to trash', danger: true,
      message: 'The folder is moved to library/.trash/. Nothing is deleted, and you can move it back by hand.' };
    if (!(await confirmDialog(question))) return;
    try {
      await api.trashVideo(id);
      libraryChanged();
      showToast('Moved to trash');
      leaveAnyway = true;
      navigate('/', { replace: true });
    } catch (e) {
      showError(e.message);
    }
  }

  async function importCopy() {
    try {
      const v = await api.importVideo(id);
      libraryChanged();
      showToast('Copied into the library');
      navigate(editUrl(v.id), { replace: true });
    } catch (e) {
      showError(e.message);
    }
  }

  const webState = $derived(
    !video ? null
    : video.transcode?.state === 'failed' ? { tone: 'bad', text: 'Conversion failed' }
    : video.transcode ? { tone: 'warn', text: video.transcode.state === 'queued' ? 'Waiting to convert' : `Converting ${Math.floor((video.transcode.progress ?? 0) * 100)}%` }
    : video.web ? { tone: 'good', text: 'Web copy ready' }
    : { tone: 'neutral', text: 'Plays as-is' });
</script>

<svelte:window onkeydown={saveByKey} />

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
                <Button icon="edit" onclick={suggest}>Suggest title, description and tags</Button>
                <span class="hint">Frames, the faces it knows, what's said and what MiTube knows go to <b>{session.features.aiTitlesHost}</b>.
                  {#if video.titleModel}The current title is by {video.titleModel}.{/if}
                  {#if video.descriptionModel}The current description is by {video.descriptionModel}.{/if}</span>
              </div>
            {/if}
          </div>
        {/if}
        <DetailsForm bind:details dateHint={video.dateGuessed ? "Unknown: this is only the file's date. Do you know when it was filmed?" : ''} />
        <div class="card card-body history">
          <h2>History</h2>
          <VideoHistory {id} version={historyVersion} onrestore={restored} />
        </div>
      </section>

      <aside>
        <div class="card">
          <!-- svelte-ignore a11y_media_has_caption -->
          <video bind:this={el} src={videoSrc(id, { web: video.web })} controls preload="metadata" playsinline></video>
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

        {#if session.features.faces}
          <div class="card card-body">
            <h2>Faces</h2>
            {#if !faces?.scanned}
              <p class="hint">Not looked at yet: MiTube finds faces in the background.</p>
            {:else if !shownFaces.length}
              <p class="hint">No faces found.</p>
            {:else}
              <ul class="faces">
                {#each shownFaces as f (f.n)}
                  <li>
                    <button type="button" onclick={() => nameFace(f)} title={f.person ? `${f.person} (change)` : 'Name this face'}>
                      <img src={faceUrl(f)} alt="" />
                      <span class:guess={!f.person}>{f.person || (f.like ? `${f.like}?` : 'Who?')}</span>
                    </button>
                  </li>
                {/each}
              </ul>
              <p class="hint">Click a face to name it. Names join People, and MiTube looks for them in other videos.</p>
            {/if}
          </div>
        {/if}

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
                  {#if video.subtitlesEdited}Lines were fixed by hand, so <i>Redo subtitles</i> on the Tasks page leaves them be.{/if}
                  Saved as <code>{video.subtitles}</code> next to the video.</p>
              {:else}
                <p class="hint">Writes down what's said, in its language. The sound is sent to <b>{session.features.subtitlesHost}</b>.</p>
              {/if}
              {#if video.subtitles}<p class="hint">Wrong language? Say which one is spoken in it, and redo them.</p>{/if}
              <div class="row end">
                <SelectField label="Language" bind:value={spoken} options={spokenOptions} />
                <Button icon="refresh" disabled={!video.audioCodec} onclick={makeSubtitles}>{video.subtitles ? 'Redo subtitles' : 'Make subtitles'}</Button>
              </div>
            {/if}
          </div>
        {/if}
        {#if video.source}
          <div class="card card-body">
            <h2>Keep a copy</h2>
            <p class="hint">Copies the file into your library, with its details and comments, so it's archived with the
              rest even if {video.source} goes away.{#if dirty} Save your changes first.{/if}</p>
            <Button icon="library" disabled={dirty} onclick={importCopy}>Import into library</Button>
          </div>
        {/if}
        <div class="card card-body danger">
          <h2>Remove</h2>
          {#if video.source}
            <p class="hint">Hides it from MiTube. The file stays in {video.source}; put it back from the Inbox.</p>
            <Button icon="delete" onclick={hide}>Hide</Button>
          {:else}
            <p class="hint">Moves the folder to <code>library/.trash/</code>. MiTube never deletes your files.</p>
            <Button icon="delete" onclick={trash}>Move to trash</Button>
          {/if}
        </div>
      </aside>
    </div>

    {#if dirty}
      <div class="save-bar" role="region" aria-label="Unsaved changes">
        <span>Unsaved changes</span>
        <Button variant="ghost" onclick={discard}>Discard</Button>
        <Button variant="filled" onclick={save} disabled={saving}>{saving ? 'Saving…' : 'Save'}</Button>
      </div>
    {/if}
  </Page>
  {#if naming}
    <FaceReview group={naming} title={naming.faces[0].person ? 'Change name' : undefined} onclose={() => (naming = null)} ondone={(undo) => { naming = null; syncFaces(); showUndo(undo.message, undo.run); }} />
  {/if}
{/if}

<style>
  .ai { margin-bottom: var(--sp-5); }
  /* Stays in sight at the bottom while there's something to save; the header's Save scrolls away. */
  .save-bar {
    position: sticky; bottom: calc(var(--sp-3) + var(--safe-bottom)); z-index: 50; align-self: center;
    display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-4);
    border-radius: var(--r-pill); background: var(--bg); box-shadow: var(--shadow), 0 0 0 1px var(--border);
  }
  .save-bar span { margin-right: var(--sp-2); color: var(--text-2); font-size: var(--fs-sm); }
  .history { margin-top: var(--sp-5); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); }
  .row.end { align-items: flex-end; }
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
  .faces { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .faces button { display: flex; flex-direction: column; align-items: center; gap: 4px; width: 72px; padding: 0; border: 0; background: none; cursor: pointer; }
  .faces img { width: 64px; height: 64px; border-radius: 50%; object-fit: cover; }
  .faces button:hover img { outline: 2px solid var(--focus); outline-offset: 2px; }
  .faces span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-xs); }
  .faces .guess { color: var(--text-2); }
  .err { color: var(--brand); }
  dl { display: grid; grid-template-columns: auto 1fr; gap: 6px var(--sp-3); margin: 0; font-size: var(--fs-sm); }
  dt { color: var(--text-2); }
  dd { margin: 0; overflow-wrap: anywhere; }
  code { font-size: var(--fs-xs); }
</style>
